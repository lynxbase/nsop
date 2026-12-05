#!/bin/sh
# usage: github-setup.sh [--yes]
# Applies the repository settings the release process relies on; RELEASING.md
# lists them. Safe to run again.
# Needs gh, signed in as an administrator of the repository.
set -eu

assume_yes=0
while [ $# -gt 0 ]; do
    case $1 in
    --yes) assume_yes=1 ;;
    *)
        echo "usage: github-setup.sh [--yes]" >&2
        exit 2
        ;;
    esac
    shift
done

repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
org=${repo%/*}

echo "This changes the settings of $repo."
if [ "$assume_yes" -eq 0 ]; then
    printf 'Continue? [y/N] '
    read -r answer
    case $answer in
    y | Y | yes) ;;
    *) exit 1 ;;
    esac
fi

say()
{
    printf '%s\n' "- $*"
}

# ruleset <name>: creates the ruleset read from stdin, or replaces the one of that name.
ruleset()
{
    id=$(gh api "repos/$repo/rulesets" --jq ".[] | select(.name == \"$1\") | .id")
    if [ -n "$id" ]; then
        gh api --silent -X PUT "repos/$repo/rulesets/$id" --input -
    else
        gh api --silent -X POST "repos/$repo/rulesets" --input -
    fi
    say "rules: $1"
}

# A repository cannot allow what its organization forbids, and only an owner
# of the organization can change that.
if ! gh api --silent -X PUT "repos/$repo/actions/permissions/workflow" \
    -f default_workflow_permissions=read -F can_approve_pull_request_reviews=true; then
    cat >&2 <<EOF
Allow it for the organization first, then run this again:
  https://github.com/organizations/$org/settings/actions
  Workflow permissions: Allow GitHub Actions to create and approve pull requests
EOF
    exit 1
fi
say 'workflows may open pull requests'

gh api --silent -X PUT "repos/$repo/immutable-releases"
say 'published releases are immutable'

gh api --silent -X PUT "repos/$repo/private-vulnerability-reporting"
say 'vulnerabilities can be reported privately'

# The release workflow runs on the pushed tag, so the environment admits
# version tags and nothing else.
gh api --silent -X PUT "repos/$repo/environments/release" --input - <<JSON
{
  "reviewers": [{ "type": "User", "id": $(gh api user --jq .id) }],
  "prevent_self_review": false,
  "deployment_branch_policy": { "protected_branches": false, "custom_branch_policies": true }
}
JSON
if ! gh api "repos/$repo/environments/release/deployment-branch-policies" \
    --jq '.branch_policies[] | select(.type == "tag") | .name' | grep -qxF 'v*'; then
    gh api --silent -X POST "repos/$repo/environments/release/deployment-branch-policies" \
        -f name='v*' -f type=tag
fi
say 'the release environment waits for your approval and admits the tags v* alone'

ruleset 'Branches' <<'JSON'
{
  "name": "Branches",
  "target": "branch",
  "enforcement": "active",
  "conditions": {
    "ref_name": { "include": ["~DEFAULT_BRANCH"], "exclude": [] }
  },
  "rules": [
    { "type": "deletion" },
    { "type": "non_fast_forward" }
  ]
}
JSON

# A pushed version tag is a release: it can be neither moved nor deleted.
ruleset 'Release tags' <<'JSON'
{
  "name": "Release tags",
  "target": "tag",
  "enforcement": "active",
  "conditions": {
    "ref_name": { "include": ["refs/tags/v*"], "exclude": [] }
  },
  "rules": [
    { "type": "deletion" },
    { "type": "non_fast_forward" },
    { "type": "update" }
  ]
}
JSON
