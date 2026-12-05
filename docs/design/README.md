# Design mockups

The source of each screen is a static HTML file with inline styles; the eight
files share one stylesheet (the `<style>` block in `<helmet>`). `screens/` holds
a 1440 px render of each.

| Screen | Source | Render |
|---|---|---|
| Releases (start page) | `Releases.dc.html` | `screens/releases.png` |
| Releases with the repository chooser open and a filter typed | `ReposOpen.dc.html` | `screens/repos-open.png` |
| Search overlay | `Search.dc.html` | `screens/search.png` |
| Release: micro benchmarks | `Main.dc.html` | `screens/release.png` |
| Benchmark: history and CPU profile | `Detail.dc.html` | `screens/benchmark.png` |
| Compare versions | `Compare.dc.html` | `screens/compare.png` |
| Systems: one suite | `Systems.dc.html` | `screens/systems.png` |
| Query: one query, all systems | `Query.dc.html` | `screens/query.png` |

All numbers in the mockups are placeholders for layout. Links between the
files (`Main.dc.html`, `Compare.dc.html`, ...) stand for the routes in
[architecture.md](../architecture.md#routes).
