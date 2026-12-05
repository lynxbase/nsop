// Package suite holds the formats of suites, the benchmarks that compare a
// repository's own system with other systems: the declaration nsop.toml,
// the result file result.json and the suite definition suite.json. It
// parses and validates them, derives the identity of an environment,
// matches a result with a micro benchmark run, and converts the result
// files that ClickBench and JSONBench publish. docs/suites.md is the
// specification.
package suite
