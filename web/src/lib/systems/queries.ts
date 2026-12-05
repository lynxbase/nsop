// The JSONBench queries in each system's language, as the suite scripts of
// github.com/ClickHouse/JSONBench and github.com/lynxbase/ClickBench write
// them, laid out over several lines.

import type { QueryDef } from './types.ts';

const posts = `'app.bsky.feed.post', 'app.bsky.feed.repost', 'app.bsky.feed.like'`;

export const jsonbenchQueries: QueryDef[] = [
	{
		key: 'q1',
		label: 'Q1',
		title: 'Events by collection',
		kind: 'aggregation query',
		texts: {
			lynxdb: `source=bluesky
| stats count() as count by commit.collection
| sort - count`,
			clickhouse: `SELECT data.commit.collection AS event,
       count() AS count
FROM bluesky
GROUP BY event
ORDER BY count DESC;`,
			victorialogs: `*
| by (commit.collection) count() count
| sort (count desc)`,
			elasticsearch: `FROM bluesky
| STATS count = COUNT() BY commit.collection
| SORT count DESC`,
			duckdb: `SELECT j->>'$.commit.collection' AS event,
       count() AS count
FROM bluesky
GROUP BY event
ORDER BY count DESC;`,
			greptimedb: `SELECT commit_collection AS event,
       count(1) AS cnt
FROM bluesky
GROUP BY event
ORDER BY cnt DESC;`,
			starrocks: `SELECT get_json_string(data, 'commit.collection') AS event,
       count() AS count
FROM bluesky
GROUP BY event
ORDER BY count DESC;`,
			doris: `SELECT collection AS event,
       COUNT(*) AS count
FROM bluesky
GROUP BY event
ORDER BY count DESC;`,
			opensearch: `{
  "size": 0,
  "aggs": {
    "event": {
      "terms": { "field": "commit.collection", "missing": "", "size": 10000 }
    }
  }
}`,
			serenedb: `SELECT data->'commit'->>'collection' AS event,
       count(*) AS count
FROM bluesky
GROUP BY event
ORDER BY count DESC;`,
			quickwit: `{
  "query": "*",
  "max_hits": 0,
  "aggs": {
    "events": {
      "terms": { "field": "commit.collection", "order": { "_count": "desc" }, "size": 1000 }
    }
  }
}`
		}
	},
	{
		key: 'q2',
		label: 'Q2',
		title: 'Events and distinct users by collection, creates only',
		kind: 'aggregation query',
		texts: {
			lynxdb: `source=bluesky
| where kind = 'commit' and commit.operation = 'create'
| stats count() as count, distinct_count(did) as users by commit.collection
| fields commit.collection, count, users
| sort - count, commit.collection`,
			clickhouse: `SELECT data.commit.collection AS event,
       count() AS count,
       uniqExact(data.did) AS users
FROM bluesky
WHERE data.kind = 'commit'
  AND data.commit.operation = 'create'
GROUP BY event
ORDER BY count DESC;`,
			victorialogs: `{kind=commit, commit.operation=create}
| by (commit.collection) count() count, count_uniq(did) users
| sort (count desc)`,
			elasticsearch: `FROM bluesky
| WHERE kind == "commit" AND commit.operation == "create"
| STATS users = COUNT_DISTINCT(did, 40000), count = COUNT() BY commit.collection
| SORT count DESC`,
			duckdb: `SELECT j->>'$.commit.collection' AS event,
       count() AS count,
       count(DISTINCT j->>'$.did') AS users
FROM bluesky
WHERE (j->>'$.kind' = 'commit')
  AND (j->>'$.commit.operation' = 'create')
GROUP BY event
ORDER BY count DESC;`,
			greptimedb: `SELECT commit_collection AS event,
       count(1) AS cnt,
       count(DISTINCT did) AS users
FROM bluesky
WHERE kind = 'commit'
  AND commit_operation = 'create'
GROUP BY event
ORDER BY cnt DESC;`,
			starrocks: `SELECT get_json_string(data, 'commit.collection') AS event,
       count() AS count,
       count(DISTINCT get_json_string(data, 'did')) AS users
FROM bluesky
WHERE get_json_string(data, 'kind') = 'commit'
  AND get_json_string(data, 'commit.operation') = 'create'
GROUP BY event
ORDER BY count DESC;`,
			doris: `SELECT collection AS event,
       COUNT(*) AS count,
       COUNT(DISTINCT did) AS users
FROM bluesky
WHERE kind = 'commit'
  AND operation = 'create'
GROUP BY event
ORDER BY count DESC;`,
			opensearch: `{
  "size": 0,
  "query": { "bool": { "filter": [
    { "term": { "kind": "commit" } },
    { "term": { "commit.operation": "create" } }
  ] } },
  "aggs": {
    "event": {
      "terms": { "field": "commit.collection", "size": 10000 },
      "aggs": { "users": { "cardinality": { "field": "did", "precision_threshold": 40000 } } }
    }
  }
}`,
			serenedb: `SELECT data->'commit'->>'collection' AS event,
       count(*) AS count,
       count(DISTINCT data->>'did') AS users
FROM bluesky
WHERE data->>'kind' = 'commit'
  AND data->'commit'->>'operation' = 'create'
GROUP BY event
ORDER BY count DESC;`,
			quickwit: `{
  "query": "kind:commit AND commit.operation:create",
  "max_hits": 0,
  "aggs": {
    "events": {
      "terms": { "field": "commit.collection", "order": { "_count": "desc" }, "size": 1000 },
      "aggs": { "users": { "cardinality": { "field": "did" } } }
    }
  }
}`
		}
	},
	{
		key: 'q3',
		label: 'Q3',
		title: 'Posts, reposts and likes by hour of day',
		kind: 'aggregation query',
		texts: {
			lynxdb: `source=bluesky
| where kind = 'commit' and commit.operation = 'create'
    and commit.collection in (${posts})
| eval hour_of_day = hour(_time)
| stats count() as count by commit.collection, hour_of_day
| sort hour_of_day, commit.collection`,
			clickhouse: `SELECT data.commit.collection AS event,
       toHour(fromUnixTimestamp64Micro(data.time_us)) AS hour_of_day,
       count() AS count
FROM bluesky
WHERE data.kind = 'commit'
  AND data.commit.operation = 'create'
  AND data.commit.collection IN [${posts}]
GROUP BY event, hour_of_day
ORDER BY hour_of_day, event;`,
			victorialogs: String.raw`{kind=commit, commit.operation=create, commit.collection=~"app\\.bsky\\.feed\\.(post|repost|like)"}
| math floor(_time / 1h) % 24 hour_of_day
| by (commit.collection, hour_of_day) count() count
| sort (hour_of_day, commit.collection)`,
			elasticsearch: `FROM bluesky
| WHERE kind == "commit" AND commit.operation == "create"
    AND commit.collection IN ("app.bsky.feed.post", "app.bsky.feed.repost", "app.bsky.feed.like")
| STATS count = COUNT() BY commit.collection, DATE_EXTRACT("hour_of_day", time_us)
| SORT count, commit.collection`,
			duckdb: `SELECT j->>'$.commit.collection' AS event,
       hour(TO_TIMESTAMP(CAST(j->>'$.time_us' AS BIGINT) / 1000000)) AS hour_of_day,
       count() AS count
FROM bluesky
WHERE (j->>'$.kind' = 'commit')
  AND (j->>'$.commit.operation' = 'create')
  AND (j->>'$.commit.collection' IN [${posts}])
GROUP BY event, hour_of_day
ORDER BY hour_of_day, event;`,
			greptimedb: `SELECT commit_collection AS event,
       date_part('hour', time_us) AS hour_of_day,
       count(1) AS cnt
FROM bluesky
WHERE kind = 'commit'
  AND commit_operation = 'create'
  AND commit_collection IN (${posts})
GROUP BY event, hour_of_day
ORDER BY hour_of_day, event;`,
			starrocks: `SELECT get_json_string(data, 'commit.collection') AS event,
       hour_from_unixtime(get_json_int(data, 'time_us') / 1000000) AS hour_of_day,
       count() AS count
FROM bluesky
WHERE get_json_string(data, 'kind') = 'commit'
  AND get_json_string(data, 'commit.operation') = 'create'
  AND array_contains([${posts}],
                     get_json_string(data, 'commit.collection'))
GROUP BY event, hour_of_day
ORDER BY hour_of_day, event;`,
			doris: `SELECT collection AS event,
       HOUR(time) AS hour_of_day,
       COUNT(*) AS count
FROM bluesky
WHERE kind = 'commit'
  AND operation = 'create'
  AND collection IN (${posts})
GROUP BY event, hour_of_day
ORDER BY hour_of_day, event;`,
			opensearch: `{
  "size": 0,
  "query": { "bool": { "filter": [
    { "term": { "kind": "commit" } },
    { "term": { "commit.operation": "create" } },
    { "terms": { "commit.collection": ["app.bsky.feed.post", "app.bsky.feed.repost", "app.bsky.feed.like"] } }
  ] } },
  "aggs": {
    "event": {
      "terms": { "field": "commit.collection", "size": 3 },
      "aggs": { "hour_of_day": { "terms": {
        "script": "(doc['time_us'].value / 3600000000L) % 24", "size": 24
      } } }
    }
  }
}`,
			serenedb: `SELECT data->'commit'->>'collection' AS event,
       extract(hour FROM to_timestamp((data->>'time_us')::bigint / 1000000)) AS hour_of_day,
       count(*) AS count
FROM bluesky
WHERE data->>'kind' = 'commit'
  AND data->'commit'->>'operation' = 'create'
  AND data->'commit'->>'collection' IN (${posts})
GROUP BY event, hour_of_day
ORDER BY hour_of_day, event;`,
			quickwit: null
		}
	},
	{
		key: 'q4',
		label: 'Q4',
		title: 'First three users to post',
		kind: 'top-n query',
		texts: {
			lynxdb: `source=bluesky
| where kind = 'commit' and commit.operation = 'create'
    and commit.collection = 'app.bsky.feed.post'
| stats min(_time) as first_post_ts by did
| sort first_post_ts
| head 3`,
			clickhouse: `SELECT data.did::String AS user_id,
       min(fromUnixTimestamp64Micro(data.time_us)) AS first_post_ts
FROM bluesky
WHERE data.kind = 'commit'
  AND data.commit.operation = 'create'
  AND data.commit.collection = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY first_post_ts ASC
LIMIT 3;`,
			victorialogs: `{kind=commit, commit.operation=create, commit.collection=app.bsky.feed.post}
| by (did) min(_time) first_post_ts
| first 3 (first_post_ts)`,
			elasticsearch: `FROM bluesky
| WHERE kind == "commit" AND commit.operation == "create"
    AND commit.collection == "app.bsky.feed.post"
| STATS first_post_ts = MIN(time_us) BY did
| SORT first_post_ts ASC
| LIMIT 3`,
			duckdb: `SELECT j->>'$.did'::String AS user_id,
       TO_TIMESTAMP(CAST(MIN(j->>'$.time_us') AS BIGINT) / 1000000) AS first_post_date
FROM bluesky
WHERE (j->>'$.kind' = 'commit')
  AND (j->>'$.commit.operation' = 'create')
  AND (j->>'$.commit.collection' = 'app.bsky.feed.post')
GROUP BY user_id
ORDER BY first_post_date ASC
LIMIT 3;`,
			greptimedb: `SELECT did AS user_id,
       min(time_us) AS first_post_ts
FROM bluesky
WHERE kind = 'commit'
  AND commit_operation = 'create'
  AND commit_collection = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY first_post_ts ASC
LIMIT 3;`,
			starrocks: `SELECT get_json_string(data, 'did') AS user_id,
       to_datetime(min(get_json_int(data, 'time_us')), 6) AS first_post_date
FROM bluesky
WHERE get_json_string(data, 'kind') = 'commit'
  AND get_json_string(data, 'commit.operation') = 'create'
  AND get_json_string(data, 'commit.collection') = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY first_post_date ASC
LIMIT 3;`,
			doris: `SELECT did AS user_id,
       MIN(time) AS first_post_ts
FROM bluesky
WHERE kind = 'commit'
  AND operation = 'create'
  AND collection = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY first_post_ts ASC
LIMIT 3;`,
			opensearch: `{
  "size": 0,
  "query": { "bool": { "filter": [
    { "term": { "kind": "commit" } },
    { "term": { "commit.operation": "create" } },
    { "term": { "commit.collection": "app.bsky.feed.post" } }
  ] } },
  "aggs": {
    "user_id": {
      "terms": { "field": "did", "size": 3, "order": { "first_post_ts": "asc" } },
      "aggs": { "first_post_ts": { "min": { "field": "time_us" } } }
    }
  }
}`,
			serenedb: `SELECT data->>'did' AS user_id,
       to_timestamp(min((data->>'time_us')::bigint) / 1000000) AS first_post_ts
FROM bluesky
WHERE data->>'kind' = 'commit'
  AND data->'commit'->>'operation' = 'create'
  AND data->'commit'->>'collection' = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY first_post_ts ASC
LIMIT 3;`,
			quickwit: `{
  "query": "kind:commit AND commit.operation:create AND commit.collection:app.bsky.feed.post",
  "max_hits": 0,
  "aggs": {
    "users": {
      "terms": { "field": "did", "order": { "first_post": "asc" }, "size": 3 },
      "aggs": { "first_post": { "min": { "field": "time_us" } } }
    }
  }
}`
		}
	},
	{
		key: 'q5',
		label: 'Q5',
		title: 'Three users with the longest posting activity',
		kind: 'top-n query',
		texts: {
			lynxdb: `source=bluesky
| where kind = 'commit' and commit.operation = 'create'
    and commit.collection = 'app.bsky.feed.post'
| stats min(_time) as tmin, max(_time) as tmax by did
| eval activity_span = timestampdiff(MILLISECOND, tmin, tmax)
| fields did, activity_span
| sort - activity_span
| head 3`,
			clickhouse: `SELECT data.did::String AS user_id,
       date_diff('milliseconds',
                 min(fromUnixTimestamp64Micro(data.time_us)),
                 max(fromUnixTimestamp64Micro(data.time_us))) AS activity_span
FROM bluesky
WHERE data.kind = 'commit'
  AND data.commit.operation = 'create'
  AND data.commit.collection = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY activity_span DESC
LIMIT 3;`,
			victorialogs: `{kind=commit, commit.operation=create, commit.collection=app.bsky.feed.post}
| by (did) min(_time) tmin, max(_time) tmax
| math round((tmax - tmin) / 1e6) activity_span
| keep did, activity_span
| first 3 (activity_span desc)`,
			elasticsearch: `FROM bluesky
| WHERE kind == "commit" AND commit.operation == "create"
    AND commit.collection == "app.bsky.feed.post"
| STATS activity_span = DATE_DIFF("millisecond", MIN(time_us), MAX(time_us)) BY did
| SORT activity_span DESC
| LIMIT 3`,
			duckdb: `SELECT j->>'$.did'::String AS user_id,
       date_diff('milliseconds',
                 TO_TIMESTAMP(CAST(MIN(j->>'$.time_us') AS BIGINT) / 1000000),
                 TO_TIMESTAMP(CAST(MAX(j->>'$.time_us') AS BIGINT) / 1000000)) AS activity_span
FROM bluesky
WHERE (j->>'$.kind' = 'commit')
  AND (j->>'$.commit.operation' = 'create')
  AND (j->>'$.commit.collection' = 'app.bsky.feed.post')
GROUP BY user_id
ORDER BY activity_span DESC
LIMIT 3;`,
			greptimedb: `SELECT did AS user_id,
       date_part('millisecond', max(time_us) - min(time_us)) AS activity_span
FROM bluesky
WHERE kind = 'commit'
  AND commit_operation = 'create'
  AND commit_collection = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY activity_span DESC
LIMIT 3;`,
			starrocks: `SELECT get_json_string(data, 'did') AS user_id,
       date_diff('millisecond',
                 to_datetime(min(get_json_int(data, 'time_us')), 6),
                 to_datetime(max(get_json_int(data, 'time_us')), 6)) AS activity_span
FROM bluesky
WHERE get_json_string(data, 'kind') = 'commit'
  AND get_json_string(data, 'commit.operation') = 'create'
  AND get_json_string(data, 'commit.collection') = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY activity_span DESC
LIMIT 3;`,
			doris: `SELECT did AS user_id,
       MILLISECONDS_DIFF(MAX(time), MIN(time)) AS activity_span
FROM bluesky
WHERE kind = 'commit'
  AND operation = 'create'
  AND collection = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY activity_span DESC
LIMIT 3;`,
			opensearch: `{
  "size": 0,
  "query": { "bool": { "filter": [
    { "term": { "kind": "commit" } },
    { "term": { "commit.operation": "create" } },
    { "term": { "commit.collection": "app.bsky.feed.post" } }
  ] } },
  "aggs": {
    "activity_span": {
      "scripted_metric": {
        "init_script": "state.m = new HashMap(); state.top = new ArrayList();",
        "map_script": "String d = doc['did'].value; long t = doc['time_us'].value; ...",
        "combine_script": "return state.top;",
        "reduce_script": "List all = new ArrayList(); for (def s : states) { ... }"
      }
    }
  }
}`,
			serenedb: `SELECT data->>'did' AS user_id,
       (max((data->>'time_us')::bigint) - min((data->>'time_us')::bigint)) / 1000 AS activity_span
FROM bluesky
WHERE data->>'kind' = 'commit'
  AND data->'commit'->>'operation' = 'create'
  AND data->'commit'->>'collection' = 'app.bsky.feed.post'
GROUP BY user_id
ORDER BY activity_span DESC
LIMIT 3;`,
			quickwit: null
		}
	}
];
