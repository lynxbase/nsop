# Changelog

Every release of nsop, newest first. RELEASING.md says what a version promises.

## 0.7.2 (2026-12-27)

### Bug Fix

- Use the suite default metric in systems links ([ff05dad](https://github.com/lynxbase/nsop/commit/ff05dadbe8e865a93719af6fa3f385f5f9985783))

### Documentation

- Record the 0.7.1 changelog ([90ef4d6](https://github.com/lynxbase/nsop/commit/90ef4d62c504af871b8d33a7cc0d57042f28ada5))

### Testing

- Cover the systems metric toggle links ([2087187](https://github.com/lynxbase/nsop/commit/20871872185c698325bd5de8eafaf9a9fcac8ef6))

### Build and Tooling

- Bump the modules group across 1 directory with 7 updates ([375424d](https://github.com/lynxbase/nsop/commit/375424da355a0b0d0100239a0860a5c8fc40c5db))
- Bump the images group across 1 directory with 2 updates ([cb720e6](https://github.com/lynxbase/nsop/commit/cb720e6a1a7666742cf43ed6829b6437f396fcd5))
- Bump the actions group across 2 directories with 1 update ([e1fcaa0](https://github.com/lynxbase/nsop/commit/e1fcaa01dda1c44bbc8b9d69cb11afdfa5edc33a))
- Bump the modules group with 6 updates ([0dee8c7](https://github.com/lynxbase/nsop/commit/0dee8c77407370547741f906d2dc889f2b03d923))
- Bump the actions group across 2 directories with 1 update ([7ce9837](https://github.com/lynxbase/nsop/commit/7ce9837d2606b3dfe815bbae4dd8ea75b815cef7))
- Bump moby/buildkit ([511daf3](https://github.com/lynxbase/nsop/commit/511daf35c84cd58289865d32a415caf2803084e2))

## 0.7.1 (2026-12-07)

### Bug Fix

- Rewrite a stored result of the same id under import --replace ([a903747](https://github.com/lynxbase/nsop/commit/a903747f3a1993ce940779dde1fa0d94781cb327))
- Sync a suite result rewritten in place ([f645489](https://github.com/lynxbase/nsop/commit/f6454892a62e27446c14ed9d5f2232f469fa0f7b))

### Documentation

- Record the 0.7.0 changelog ([d16c0d0](https://github.com/lynxbase/nsop/commit/d16c0d064da0a1dcaf9d7bf6211b4eb637225a99))

## 0.7.0 (2026-12-07)

### New Feature

- Score a suite by the rules of jsonbench ([d3504b7](https://github.com/lynxbase/nsop/commit/d3504b7b307aa05aa0d0aac4effad940e0d1697e))
- Name the jsonbench weights and loaded share on the Systems screen ([b85e0c4](https://github.com/lynxbase/nsop/commit/b85e0c4799dc6e0f18a3f47bb70e6175ea047240))

### Refactoring

- Hold the clickbench rule set as page rules with constants ([501e3cf](https://github.com/lynxbase/nsop/commit/501e3cfdbea26dc64f8cb74fa309260cdbbd3054))

### Documentation

- Record the 0.6.0 changelog ([ca915eb](https://github.com/lynxbase/nsop/commit/ca915ebbbfa8fc9c3107784ed93df8724ac43c35))

## 0.6.0 (2026-12-07)

### New Feature

- Score a suite by the rules of clickbench or searchbench ([006fd04](https://github.com/lynxbase/nsop/commit/006fd043f9b258cb0690461ff70e4aa89eb7de20))
- Show a suite on the Systems screen by its scoring rules ([f62dd4b](https://github.com/lynxbase/nsop/commit/f62dd4b72af193ecf98dc310910082e2dc04c1ec))

### Documentation

- Record the 0.4.3 changelog ([796bc37](https://github.com/lynxbase/nsop/commit/796bc37c2106b44b4e916af385f989804a597b9b))
- Describe the scoring rule sets of a suite ([2f7a7f8](https://github.com/lynxbase/nsop/commit/2f7a7f8e39cd6c546a8973f8bb508fc472a5bc58))

## 0.5.0 (2026-12-07)

### New Feature

- Accept a missing rule in a suite declaration ([ee63206](https://github.com/lynxbase/nsop/commit/ee63206da970179f7cd608f3fbf998d0ea5290fd))
- Rank suite results by completed queries under the coverage rule ([e190b48](https://github.com/lynxbase/nsop/commit/e190b48a95a3f01cfcf40ce18c982347d94a3b31))
- Show completed queries and coverage gaps on the Systems screen ([25df0c7](https://github.com/lynxbase/nsop/commit/25df0c78616f8724e9ecdceded90292b70e8fe66))

### Documentation

- Describe the missing rule of a suite ([a62d552](https://github.com/lynxbase/nsop/commit/a62d55246ba9c4fcc3da658dc98e14be4c86d44f))

## 0.4.3 (2026-12-07)

### Bug Fix

- Show n/a for a suite cell without a successful attempt ([2deb548](https://github.com/lynxbase/nsop/commit/2deb548821a86988d046f47e3b7e00a94071e38d))

### Documentation

- Record the 0.4.2 changelog ([04f1b99](https://github.com/lynxbase/nsop/commit/04f1b99d6167abedca48957cb466b81d967c0a2d))

## 0.4.2 (2026-12-07)

### Bug Fix

- Link nsop in the source cell of a result nsop ran ([0cdd1a1](https://github.com/lynxbase/nsop/commit/0cdd1a18eda01bc1dce0cc5f818d1077efbc6812))

### Documentation

- Record the 0.4.1 changelog ([7d4346d](https://github.com/lynxbase/nsop/commit/7d4346d0e2ee0fce93839f3e0ff008ba9144aaa7))

## 0.4.1 (2026-12-07)

### Bug Fix

- State only the facts all results of a suite machine share ([382f02e](https://github.com/lynxbase/nsop/commit/382f02eebf6f7b33e20289b82e50a7a82d9f1f70))
- Show each suite result's own hardware in its titles ([e0301e6](https://github.com/lynxbase/nsop/commit/e0301e67281744c30f5e2b36447ca208cdaa1118))

### Documentation

- Record the 0.4.0 changelog ([1f6e9f0](https://github.com/lynxbase/nsop/commit/1f6e9f07d78844f7d3e2922baea51e0ae6266d08))
- Describe the spec of a suite machine and per-result hardware ([7f6af46](https://github.com/lynxbase/nsop/commit/7f6af46b5e480040701a9b7bf4523da11413dc8f))

## 0.4.0 (2026-12-06)

### Backward Incompatible Change

- Address a run by its ref and environment ([3e34df4](https://github.com/lynxbase/nsop/commit/3e34df437846ebb1290b92036a6c3a040b5d9a18))

### New Feature

- Name the machine of each run and resolve refs on a machine ([d2cb491](https://github.com/lynxbase/nsop/commit/d2cb491acb0fe428b55b27eb8eb6bad6a26734a8))
- List the runs of one machine at a time on the Releases page ([b49bca7](https://github.com/lynxbase/nsop/commit/b49bca7eddcbe6eb22443965d9fd2d30ff672ce5))
- Show and switch the machine of a run on its pages ([072ab3f](https://github.com/lynxbase/nsop/commit/072ab3f952c3bebcd331a854da88c20c528bc3e3))
- Label a comparison of two machines and drop its verdict colours ([aca8668](https://github.com/lynxbase/nsop/commit/aca86680b4e9970dd7fdb1c2ef5eaddaa018246b))
- List the environment of each machine of a repository ([7c5a911](https://github.com/lynxbase/nsop/commit/7c5a9114278c428afa6effe8957583676c5c8a92))
- Show the machine of each run on the Releases page ([f00847a](https://github.com/lynxbase/nsop/commit/f00847ae1f9a136da549b27bc5cae371cc8ea53e))
- Redirect a run page to the address with its environment ([8cf7e3c](https://github.com/lynxbase/nsop/commit/8cf7e3c00e30778d959c9a812ea749ecee452fa7))
- Link every run of the web app by its address ([00fc950](https://github.com/lynxbase/nsop/commit/00fc95029538d6a7d0c91e8e9f080a00aba9fbaa))

### Bug Fix

- Compare a run only with runs on its own machine ([e0ecf2b](https://github.com/lynxbase/nsop/commit/e0ecf2b5bdf76d1d2c0a405db5df7eec87be79d1))
- Put the machine chips of the Releases page in its controls row ([43d7e87](https://github.com/lynxbase/nsop/commit/43d7e877f39d8837b01b0f00ebe497e382c9e2bb))
- Drop the explanation beside the machine row of a run ([cd1c83e](https://github.com/lynxbase/nsop/commit/cd1c83ea88a84c4c9ada980334af2e50b7440c4c))
- Show the machine row of a run only for several machines, unlabelled ([a2bd091](https://github.com/lynxbase/nsop/commit/a2bd091f376c2633b10753beeea979ff3a0cddc7))
- Shorten the note of a comparison of two machines ([94eb94d](https://github.com/lynxbase/nsop/commit/94eb94d8eb4d3247384cbe16b52610dd351ea33e))
- List a recursive function under test once ([2bd9587](https://github.com/lynxbase/nsop/commit/2bd958729c28360aaa3bcc5a428707ad5850eafc))
- Serve each function under test of a stored run once ([7fda70d](https://github.com/lynxbase/nsop/commit/7fda70d05e85ec2a61dc398e5463e110bcb16561))
- Key each list of the web app so that no repeated item stops a page ([5326aa6](https://github.com/lynxbase/nsop/commit/5326aa6330a549f09ca109fbed24e54dfafb6ffd))

### Refactoring

- Share the environment facts of a run page ([53bb503](https://github.com/lynxbase/nsop/commit/53bb503530e3136789acead31c992b90f3bef1de))

### Documentation

- Record the 0.3.1 changelog ([895fbc8](https://github.com/lynxbase/nsop/commit/895fbc8754c9f8c20b5998040aa58c885dbce2ec))
- Describe runs of several machines ([db400c1](https://github.com/lynxbase/nsop/commit/db400c1b84efa75a59108fcfa3f1e7068c1c2eca))
- Describe the environment of run.json in the API description ([7bc38d1](https://github.com/lynxbase/nsop/commit/7bc38d1e2fb81e25e5ab70e7e3b731445b3e0592))
- Describe run addresses with their environment ([b0a2882](https://github.com/lynxbase/nsop/commit/b0a28829cec963a7b5b3501d2bc056df3739a6fc))

## 0.3.1 (2026-12-06)

### Bug Fix

- Measure only the called benchmark when its name prefixes another ([5707f41](https://github.com/lynxbase/nsop/commit/5707f41e063ec60aa0abd61dcaeb74fbc7df58ab))
- Import a benchmark from its own go test call only ([e22e879](https://github.com/lynxbase/nsop/commit/e22e8791e06ccebbba534c8c023efbfd2a21801f))
- Serve each benchmark of a stored run once ([9a21a5d](https://github.com/lynxbase/nsop/commit/9a21a5d85b3920022e87077f38045254f7f04cf1))
- List each benchmark of an API answer once in the web app ([291eb72](https://github.com/lynxbase/nsop/commit/291eb721c5597044ad892a550d7723e7d425a3a8))
- Discover a benchmark whose one iteration took no measurable time ([60e752a](https://github.com/lynxbase/nsop/commit/60e752a101be489d0429575a31e0bfea520f829a))
- Keep a trailing -N of a benchmark name in a run with GOMAXPROCS 1 ([20e4b72](https://github.com/lynxbase/nsop/commit/20e4b7205fda47d12bbd14c138451785afdae400))

### Documentation

- Record the 0.3.0 changelog ([9965ad3](https://github.com/lynxbase/nsop/commit/9965ad33b1716924d22a0fdfdc440b096b1eebc4))

### Testing

- Read runs while the store changes under the catalog ([33b4a9d](https://github.com/lynxbase/nsop/commit/33b4a9de79016b3e9c88e723325b3ce457c23314))

## 0.3.0 (2026-12-06)

### New Feature

- Add --system-name to suite import ([9fd638d](https://github.com/lynxbase/nsop/commit/9fd638d213660b136b56521b7761229e2efe8709))

### Bug Fix

- Refuse a suite run whose result would be invalid before the harness ([bde58b9](https://github.com/lynxbase/nsop/commit/bde58b9ce1a1b76d79228942c4fe1ce8fade78c9))
- Keep the harness's result.json of a suite result that is invalid ([3784cf9](https://github.com/lynxbase/nsop/commit/3784cf934c259226f77107df7e961eba8c5df6fc))
- Warn when a suite import finds no run of the revision ([aa5f9c1](https://github.com/lynxbase/nsop/commit/aa5f9c102748212c3910538e33bed6e1bc353eb9))

### Documentation

- Record the 0.2.0 changelog ([7a738a5](https://github.com/lynxbase/nsop/commit/7a738a5efd82adb72e6a144bfffddd6e613fb8f5))

## 0.2.0 (2026-12-06)

### Backward Incompatible Change

- Record the branch that --ref names as the branch of a run ([a395f43](https://github.com/lynxbase/nsop/commit/a395f4301d4c31a37b723e514ecf1e762a2e61f7))

### New Feature

- Serve the download paths of nsop.lynxdb.org with a worker ([bce6684](https://github.com/lynxbase/nsop/commit/bce668415d82321a930a66c4c85ebf0ddedb7639))

### Performance Improvement

- Read the stored suite results once per import ([02866c5](https://github.com/lynxbase/nsop/commit/02866c55898005f1e9de80d5d502a506658dea40))

### Bug Fix

- Say no version in the slot-taken message of a result without one ([9abd224](https://github.com/lynxbase/nsop/commit/9abd224b797cbe706b91d5be949f41164a8ddfd2))
- Show the declared language and source of a system without results ([51ac652](https://github.com/lynxbase/nsop/commit/51ac652e53a9bcad73ab64899900c4374da57249))
- Link own query texts to where the suite's scripts are ([67cdcc2](https://github.com/lynxbase/nsop/commit/67cdcc21167f713ca34402c6763cb121482aeeb1))
- Import another repository's result as one of the given revision ([977f558](https://github.com/lynxbase/nsop/commit/977f5586c4d39ac88b7564c0ee0e94ed40252080))

### Documentation

- Record the 0.1.0 changelog ([8763340](https://github.com/lynxbase/nsop/commit/876334036b8b45881f656d151f33b75fb2aa04b8))
- Describe the worker of the download site ([23ab324](https://github.com/lynxbase/nsop/commit/23ab324e355a3136d715c60fd2a7cd106fa08112))
- Describe running a suite kept in another repository ([213ae50](https://github.com/lynxbase/nsop/commit/213ae50271ae18402b7bb846b3e59c0f1a1aea4a))

## 0.1.0 (2026-12-06)

### New Feature

- Add results store model ([ea7a655](https://github.com/lynxbase/nsop/commit/ea7a655b72ece5b4f3409ad5acadb2d13affe77c))
- Add API response types ([6fb30e8](https://github.com/lynxbase/nsop/commit/6fb30e8c37228003b1137922d5fed9524876b9fe))
- Record the functions under test per benchmark ([eab8d71](https://github.com/lynxbase/nsop/commit/eab8d71d63b460550f216d0bd2c5362a4cb364db))
- Add sample summaries and comparisons following benchstat ([4594519](https://github.com/lynxbase/nsop/commit/459451991b2a55aeb521e7496891eead1b43db22))
- Compare two runs per unit with package groups and geomeans ([3d84c79](https://github.com/lynxbase/nsop/commit/3d84c79a8ae712cce99ed056867405c1669b9016))
- Add benchmark history medians and steps ([ff4dfb0](https://github.com/lynxbase/nsop/commit/ff4dfb0d560e4dea526795d5a73afa186db3dea1))
- Write run comparisons in benchstat text format ([ec3cfa5](https://github.com/lynxbase/nsop/commit/ec3cfa51d02f75a76135d7b10486aabe77f8d4d8))
- Add results store with blobs and staged run writes ([4e28f74](https://github.com/lynxbase/nsop/commit/4e28f74a9dae05fee6dcd19ebd5c63410800201f))
- Parse go test benchmark output and find benchmark functions ([eec6efe](https://github.com/lynxbase/nsop/commit/eec6efe9200e09ea3313b4fc5556481e04428621))
- Classify source paths, build their links and read their lines ([fcd256f](https://github.com/lynxbase/nsop/commit/fcd256fa9ef7822867349c1ee783b06b9fea8bbe))
- Import run bundles and archives into the results store ([44855bc](https://github.com/lynxbase/nsop/commit/44855bc3594c978524bc5f896f774aa9c54ab369))
- Add import command with reindex ([7fd6992](https://github.com/lynxbase/nsop/commit/7fd69923f159c5978aeb48968a0d51e0c207350d))
- Add profile sample types and parsing ([bcf2029](https://github.com/lynxbase/nsop/commit/bcf2029f94c32f51653714eacf1ed2b13e3ec14e))
- Split profile symbols into short name, package and origin ([c43e5f6](https://github.com/lynxbase/nsop/commit/c43e5f680dfa753ba23998e1135f38bdd7ee7a59))
- Aggregate a profile into a call tree and function table ([1caf73c](https://github.com/lynxbase/nsop/commit/1caf73cc117128e8b26497ff738845d3112b1d62))
- Merge two profiles into one diff tree ([302ea51](https://github.com/lynxbase/nsop/commit/302ea51b23c63582a8b4b862a1dfe776085b495f))
- List the per-line source of a profiled function ([b65943d](https://github.com/lynxbase/nsop/commit/b65943d21909c541d51f98172764976b605c38de))
- Find the functions under test in a cpu profile ([992e86a](https://github.com/lynxbase/nsop/commit/992e86a3923d5c5d5e37275d0d013f25a9f5801e))
- Build the function index of a run ([c6b8f87](https://github.com/lynxbase/nsop/commit/c6b8f87e309f2d88592504a175d74074b245aa11))
- Build the function index on import ([b2659d0](https://github.com/lynxbase/nsop/commit/b2659d0f6f0f271f4ba5bde618f30634fded9746))
- Add search query parsing, name matching and ranking ([24dca8d](https://github.com/lynxbase/nsop/commit/24dca8dae2e40c8ce1e9df59c4edf0a6044e4752))
- Serve the embedded web build with an spa fallback ([e86efee](https://github.com/lynxbase/nsop/commit/e86efee61bb298f257ccf0936000b7ef925a4933))
- Add number, size and date formatting for the web app ([0127691](https://github.com/lynxbase/nsop/commit/0127691b4267ac30e7ebeab2d9ef1a301e534840))
- Add route builders and url view state helpers ([163fdcd](https://github.com/lynxbase/nsop/commit/163fdcd07a6113a343fb864e535f3c6f8d31885a))
- Add the typed api client with request sharing and a cache ([1e8b47a](https://github.com/lynxbase/nsop/commit/1e8b47ab3db79f05abe1a066777fe8113cd0dbb1))
- Add the shared stylesheet ported from the mockups ([073619d](https://github.com/lynxbase/nsop/commit/073619d9a2e9c7cdd783d2a0c67122832bc4fac7))
- Add the ui kit components ([96fa19d](https://github.com/lynxbase/nsop/commit/96fa19d9a2bf52d39f169194e0d5265ac0c8f8a5))
- Add the app layout with header, search box and fonts ([fa6d693](https://github.com/lynxbase/nsop/commit/fa6d693449c6e42e0c74a1e13d7c11c9e7ec9e26))
- Add placeholder pages for every route ([1e13d52](https://github.com/lynxbase/nsop/commit/1e13d525c9a89a49d4e9619fa05226a8564b230d))
- Add the kit page with every component in its states ([cf4b18f](https://github.com/lynxbase/nsop/commit/cf4b18f161954e0ca1fa9cf2367a3a50fbeaa6b3))
- Read release tags, parent release and commits of a run ([417ac29](https://github.com/lynxbase/nsop/commit/417ac29592f80fb91f10ac766eeac3932e0ee724))
- Add the profile panel placeholder with its props ([3d84164](https://github.com/lynxbase/nsop/commit/3d841649545fbe7e5691773c38a2abccd99ee976))
- Add a change token per run to the store ([33dee49](https://github.com/lynxbase/nsop/commit/33dee49c16ab44ca3fb760a98f03a119a18aea5c))
- Describe the loop and test case line of a benchmark function ([1dde9d3](https://github.com/lynxbase/nsop/commit/1dde9d3aefe580d38fdc2ca78b72258a70c54d64))
- Add the catalog of runs with refs, order, ranges and caches ([84dd5a9](https://github.com/lynxbase/nsop/commit/84dd5a9ab385cc4b257c486402907e04c552ec49))
- Add the json api handlers over the catalog ([e461b24](https://github.com/lynxbase/nsop/commit/e461b246146c3cef4ec8039b942fd03ec9972b88))
- Serve the site and api from the results store ([45d858a](https://github.com/lynxbase/nsop/commit/45d858a7d7b5438756d532d832d1a722578b7a31))
- Add micro runner that writes a run bundle ([159a795](https://github.com/lynxbase/nsop/commit/159a795c111e89e927f4049504ae58610f3f5ccc))
- Add run command ([16b48b3](https://github.com/lynxbase/nsop/commit/16b48b3124e6a76ac918d3adaa4ba249b7b48a4e))
- Import the bundle of a run into a results store ([fe496bc](https://github.com/lynxbase/nsop/commit/fe496bcec6ef109b287799274225e710e02b898e))
- Add the systems benchmark fixture with scores and search ([8bb48f0](https://github.com/lynxbase/nsop/commit/8bb48f0e1a1e25d03a51200366cd3e3bbbb3f1df))
- Let a toggle group leave out a default other than its first option ([d402785](https://github.com/lynxbase/nsop/commit/d40278580e1a574f0738587618d8123784ed5b94))
- Build the query screen from the systems fixture ([85fc6d2](https://github.com/lynxbase/nsop/commit/85fc6d22900c78d7ca1b7129a66447de004f3ae7))
- Build the systems screen from the systems fixture ([18ad1df](https://github.com/lynxbase/nsop/commit/18ad1df68ede9cf6ba911af30de28c22c99dc1b9))
- Let a group row toggle on a click anywhere on the row ([fa6f71a](https://github.com/lynxbase/nsop/commit/fa6f71afa50b7f8d928cc2d5112d98706c7f82e8))
- Name the copy button of a title row that copies text ([4ba2869](https://github.com/lynxbase/nsop/commit/4ba28692f0887b2805f348f08817ef1fa758bc37))
- Add the run list and benchmark table logic of the release screens ([bcc42a9](https://github.com/lynxbase/nsop/commit/bcc42a9b8177316feb0d07583a7dc67ba9bea516))
- Build the releases screen on the runs api ([074f30c](https://github.com/lynxbase/nsop/commit/074f30c0c54daf8a68383a1c1578db28647fb2bc))
- Build the release screen on the run api ([87ad7fa](https://github.com/lynxbase/nsop/commit/87ad7fa98a03a96566216adfe3ba7b4f97641641))
- Show grouped search results in the header panel ([0b519f8](https://github.com/lynxbase/nsop/commit/0b519f8a7613ad4d2e231b8ae440f4e765e4861e))
- List full search results on the search page ([b5b2621](https://github.com/lynxbase/nsop/commit/b5b262174e4d73f2f76472054983170969d784c0))
- Let a tab open a menu of values for its parameter ([a4eb96b](https://github.com/lynxbase/nsop/commit/a4eb96b2ca30e99c0b2ac5d7ebf634153c0c832b))
- Copy text that a copy button fetches on click ([06fbec2](https://github.com/lynxbase/nsop/commit/06fbec2ebe5e4c7302425836afd896eb21dfe7e1))
- Add compare view helpers, geomean bars and sample strip ([482738f](https://github.com/lynxbase/nsop/commit/482738f8b61abed10574bd7bfff74e19ff78008b))
- Build the compare screen on the compare api ([49fb696](https://github.com/lynxbase/nsop/commit/49fb696e7697d664b16a10784c8d276f9768962d))
- Diff the profile against the compare base from compare rows ([dd2e4e7](https://github.com/lynxbase/nsop/commit/dd2e4e73c359e2abd7bace9408068748189efcc1))
- Add axis and value helpers for benchmark charts ([549553c](https://github.com/lynxbase/nsop/commit/549553c720356738a34efa744e87d6eb49912560))
- Add the history and samples charts of a benchmark ([ef382b6](https://github.com/lynxbase/nsop/commit/ef382b67e67526c8367db2c70f1325d16032f423))
- Build the benchmark screen on the benchmark detail api ([a98750f](https://github.com/lynxbase/nsop/commit/a98750ffb03f0e5434dfd78f74abc868c01d16d8))
- Diff the benchmark profile against the run of the base parameter ([18ced64](https://github.com/lynxbase/nsop/commit/18ced647b67e0b97862903dd79ccb00d89b7d6d6))
- Let a toggle group show an option disabled with a reason ([7dd1959](https://github.com/lynxbase/nsop/commit/7dd19598f8c7f769203f1e951da61968d6c2de90))
- Add the flame graph model with zoom paths, search and layout ([e2c24a7](https://github.com/lynxbase/nsop/commit/e2c24a793a4a758f4c11d6aa8987858d930d7a00))
- Add the flame graph component ([edf6e8c](https://github.com/lynxbase/nsop/commit/edf6e8c9b3243a98b447b8d333637062898e2220))
- Add the profile top table and source view ([b066e3d](https://github.com/lynxbase/nsop/commit/b066e3d432a478f5323be06157f46d1ed407f59a))
- Build the profile panel with views, search and diff ([256c9c3](https://github.com/lynxbase/nsop/commit/256c9c35e4ac799fbd07d032b0f1f5f25eb40563))
- Add a test page for the profile panel ([2f79c54](https://github.com/lynxbase/nsop/commit/2f79c54b7f763e5d1570e2a4a68e6f6b2d198fc6))
- Draw the query cpu profile with the flame graph of profiles ([618b7d5](https://github.com/lynxbase/nsop/commit/618b7d53b954f704e8b13dac9e56bab62ce44eb4))
- Let the title row suffix carry a title ([fd08028](https://github.com/lynxbase/nsop/commit/fd08028ae0c24c4682afd8db43b5c7a847c15c94))
- Let toggle links with their own href keep the scroll position ([52a244f](https://github.com/lynxbase/nsop/commit/52a244fcdfef45e7bcf4e81218039bda4712ea25))
- Let a filter field take a width other than the default ([e0f56b2](https://github.com/lynxbase/nsop/commit/e0f56b21747d7b0b58588f439b0a77539a21e12c))
- Print the version, commit and build date with nsop version ([d3dd32a](https://github.com/lynxbase/nsop/commit/d3dd32abd4f3d1eca7a127ad3b76aa740388b8ec))
- Log the version at start and name it in the server header ([94a908c](https://github.com/lynxbase/nsop/commit/94a908c928c840b2229ce340b827019229712b9b))
- Write run.json last and access the store through a backend ([3bf3e6f](https://github.com/lynxbase/nsop/commit/3bf3e6fd3cbcf62e2411fd8778e89a69fa16512e))
- Keep the results store in s3 or an s3-compatible service ([605097e](https://github.com/lynxbase/nsop/commit/605097e905721714ae47cb4c47eac9cf6b17cf83))
- Add nsop sync to copy runs between stores ([a10138d](https://github.com/lynxbase/nsop/commit/a10138d782968bd11cca1502345bfd59d41154db))
- Show suites only where the store has them ([1eda54b](https://github.com/lynxbase/nsop/commit/1eda54b865dc910b08e20a44aaa643365b81023f))
- Record the origin of the benchmarked repository in run.json ([f07e794](https://github.com/lynxbase/nsop/commit/f07e794dcb31d1abe711d54d1b3e3b26944bb992))
- Group the runs of the catalog by repository ([ad0a452](https://github.com/lynxbase/nsop/commit/ad0a452907ab246ebe65974ccfd57b626c5e72ae))
- Search several runs at once and parse the repo filter ([18f134d](https://github.com/lynxbase/nsop/commit/18f134df6f64741cba8e4a0c2986972c13061f0f))
- Take a repo parameter and list repositories in the api ([d11ad33](https://github.com/lynxbase/nsop/commit/d11ad33fb51fdabb33cbc283fca63a53c52be7fa))
- Add the environment identity of measurements ([ba4b5f6](https://github.com/lynxbase/nsop/commit/ba4b5f6e9e2102ce852dcaf7fce8422e66eda667))
- Add suite declaration and result formats with validation ([7fdc628](https://github.com/lynxbase/nsop/commit/7fdc6282184067901d0a2cbb1746ef9a60cbd620))
- Match suite results with micro benchmark runs ([ca8419a](https://github.com/lynxbase/nsop/commit/ca8419a3f9a3fa9b82a3f70e646b8e0e341e878c))
- Convert clickbench and jsonbench result files ([ed2a7af](https://github.com/lynxbase/nsop/commit/ed2a7af5835ddb2ea7dcc36fcd8f7fab4bbab166))
- Carry the repository of a run in links and api requests ([06c7ee9](https://github.com/lynxbase/nsop/commit/06c7ee9c11aa1ba13e02a1d5eb4d8971bc3d007a))
- Show the repository on the Release page ([863fb5c](https://github.com/lynxbase/nsop/commit/863fb5c66756046c1f891a45b81a7d3d71c3fa54))
- Compare runs of one repository chosen on the Compare page ([61375d9](https://github.com/lynxbase/nsop/commit/61375d9a963c97faa099180bb391286b5a320fa4))
- Search every repository or one chosen in the In select ([c6f5dde](https://github.com/lynxbase/nsop/commit/c6f5dde4d5c1d2bb30e1d5a431858e2062a01249))
- Choose the repositories the Releases page lists ([7b46549](https://github.com/lynxbase/nsop/commit/7b465491f48bef92a00936229d29c784e452c0ab))
- Serve llms.txt that describes the data, api and cli to agents ([2109b70](https://github.com/lynxbase/nsop/commit/2109b705bac55eb54019b0cb9fd47bb1198416aa))
- Point agents to llms.txt from the html shell of the app ([787c08a](https://github.com/lynxbase/nsop/commit/787c08ac9e9a8f4a8b6d49d46a737e8fc5bac760))
- Describe the api in openapi.yaml and serve it ([8002fab](https://github.com/lynxbase/nsop/commit/8002fabfaf7a4415d6c1f3ccc1ee214cb4308bf8))
- Name downloads after the repository when a store holds several ([1f72fbd](https://github.com/lynxbase/nsop/commit/1f72fbdfb5bea7650a3a6c2f0c6225635a125b15))
- Serve results.json and run.json of a run as stored ([efb134a](https://github.com/lynxbase/nsop/commit/efb134aad62800b6cae1811497d667d66389b8bc))
- Download the go test output of one benchmark ([eee188d](https://github.com/lynxbase/nsop/commit/eee188d2478ac0923a9a8e429d77ef5fcb409195))
- Say when latest or a branch has no run with results ([2c76e49](https://github.com/lynxbase/nsop/commit/2c76e4939ffc65c71c39c29f2a3e2b3a1679efbe))
- Add the sample count to each benchmark row of a run ([58132f7](https://github.com/lynxbase/nsop/commit/58132f702ac1362d09752703336d87814b3e211b))
- Record the environment of runs and add nsop env ([2297ee1](https://github.com/lynxbase/nsop/commit/2297ee1c83d756d27905c700c37574e5093c57e0))
- Store suite results and copy them with nsop sync ([a91853d](https://github.com/lynxbase/nsop/commit/a91853dd80e0b20fa685e24f81f2c43a91146edb))
- Add nsop suite import, list and check ([a92cce6](https://github.com/lynxbase/nsop/commit/a92cce636b71265fe6f77d41b67c1a7448a02665))
- Accept suite results at the upload endpoint ([a4d89a7](https://github.com/lynxbase/nsop/commit/a4d89a795bc24124728e6db43876fce43bf38a02))
- Add nsop suite run ([b0ff925](https://github.com/lynxbase/nsop/commit/b0ff9252fd5488229ef1ab361d57e4c7f88e8922))
- Show the matching run in nsop suite list ([b6b4dd7](https://github.com/lynxbase/nsop/commit/b6b4dd7328ee9675cb79a299ae6439a106e602c5))
- Count faster and slower benchmarks per package in comparisons ([3211654](https://github.com/lynxbase/nsop/commit/32116540612e78849589b1ef94cb8f3f31e8c006))
- Warn when a result's repository has no runs in the store ([f0c980b](https://github.com/lynxbase/nsop/commit/f0c980bdd5ebddef2c195d877f33d60c73098359))
- Compute suite scores and pick the result of a slot ([c793e30](https://github.com/lynxbase/nsop/commit/c793e3011624158b8a31381e9f16f8eb3a6854e0))
- Build the catalogue of suite results when the store changes ([228c6cd](https://github.com/lynxbase/nsop/commit/228c6cd2e46bd08ad9d0a442da168fb6133bc26e))
- Serve suite rankings, queries and result files ([2852c88](https://github.com/lynxbase/nsop/commit/2852c883437ffde5f8c47ee2c6e41a7936936787))
- Add suite figures to the runs list and run detail ([7ac7abb](https://github.com/lynxbase/nsop/commit/7ac7abb959b4b8df5ee8f48e98323350d7932492))
- Search suite queries and take the systems scope again ([ac210c9](https://github.com/lynxbase/nsop/commit/ac210c9826c761d8fcf107d71a8652943a8d4bd0))
- Serve the profile view of a suite query ([12883a1](https://github.com/lynxbase/nsop/commit/12883a163615d76fb51046d882b814eacb4c46c4))
- Add suite requests to the API client ([7d32f97](https://github.com/lynxbase/nsop/commit/7d32f97cc9518cb5014a2ed64ec74a3f9ebce239))
- Draw suite screens, columns and search hits from the API ([503b828](https://github.com/lynxbase/nsop/commit/503b8288442e0ef40516c527ac7924664fc03edc))
- Show suite results and the environment on the Release page ([11673d2](https://github.com/lynxbase/nsop/commit/11673d28469db3d7a0d1b24e29b2cf49ada2392d))
- Name the systems of a suite query in its answer ([4533bba](https://github.com/lynxbase/nsop/commit/4533bbadef9fa4ddfd2eca385e582e94f4673bff))
- Give suite figures the title of their suite ([d75a56f](https://github.com/lynxbase/nsop/commit/d75a56fcfff1636da5c97254077c7efabb4c7d35))
- List the sample types of a query profile in its insight ([e381a79](https://github.com/lynxbase/nsop/commit/e381a79bfc945259644ab146138f106da3ef9ed9))
- Name query systems and suite figures from their own answers ([f401f43](https://github.com/lynxbase/nsop/commit/f401f4333b6950bc649654e2a5535cee60e40e52))
- Offer the sample types of a query profile ([223d9dd](https://github.com/lynxbase/nsop/commit/223d9dd258f434ef9999c53e1ac9f69578c5a60d))
- Open a query at the own version the Systems screen shows ([090f13b](https://github.com/lynxbase/nsop/commit/090f13bf10bb7ce28f27ae817d0a81191850ef1c))
- Link the scripts of a result nsop ran to its suite directory ([fb86205](https://github.com/lynxbase/nsop/commit/fb86205a2843a6f07b01026d77bfd6c86c00f954))
- Add an installer that verifies and installs a release archive ([3167717](https://github.com/lynxbase/nsop/commit/3167717625a9793ddf88148a71bc7932c8e68f2c))
- Build the download site from the published releases ([a714e06](https://github.com/lynxbase/nsop/commit/a714e06cd1f13f07baebefbf8f1b40f56f76ec1c))
- Upload the download site to the R2 bucket on a release ([28c3ffa](https://github.com/lynxbase/nsop/commit/28c3ffa6be8a00d3cf813ce9a64970a8dfcceaaa))

### Performance Improvement

- Keep small files of an object store in memory ([a5833c5](https://github.com/lynxbase/nsop/commit/a5833c5da769cb8e158cacb2ea0e0ed2592fcdbe))
- Serve only the newest 100 runs of the store ([fb244a2](https://github.com/lynxbase/nsop/commit/fb244a2ee9ead162ce415c31e7273a9d844da161))
- Keep at most 256 comparisons of runs in memory ([fe20d92](https://github.com/lynxbase/nsop/commit/fe20d92f37c5e390e01902ec438211267656bb86))
- Keep at most 16 search corpora in memory ([8d31140](https://github.com/lynxbase/nsop/commit/8d3114047b7a6c185746f21bf965aa2d5e06165d))

### Bug Fix

- Allow a change without a percentage in the API types ([5df394a](https://github.com/lynxbase/nsop/commit/5df394a58eaade920315da7f671b2f462df1accc))
- Skip macOS metadata entries in bundle archives ([d7148dd](https://github.com/lynxbase/nsop/commit/d7148dde376bf2b36631f34b63f26b0ea8174329))
- Link dependencies at incompatible major versions ([4c72bd6](https://github.com/lynxbase/nsop/commit/4c72bd6d45a0cb4ceba7d18bba0d48a17c9b930d))
- Rank search matches in the displayed name above other fields ([717f327](https://github.com/lynxbase/nsop/commit/717f3270ab4547313522c25f86500d0fcb82b89e))
- Search test file names without their _test.go suffix ([c00d58c](https://github.com/lynxbase/nsop/commit/c00d58c0afbf5326506182bfdd6d53c832c3d205))
- Import the loading store with its file extension ([6bbde3d](https://github.com/lynxbase/nsop/commit/6bbde3d04aca69c3669ad5705f1d2743b0939dc6))
- Accept read-only urls in the query parameter helpers ([c9ed962](https://github.com/lynxbase/nsop/commit/c9ed962522da18157ef2fa1fb26a71cb05149633))
- Show a change without a percentage in the delta chip ([3744f7e](https://github.com/lynxbase/nsop/commit/3744f7e649be743ed9b688f5ece75d0894624995))
- Keep p-values finite and skip the snippet without a test link ([d14e9e1](https://github.com/lynxbase/nsop/commit/d14e9e1325b72a8051d446cd6c8af2b7d6b8afc1))
- Leave github links empty when the run names no github repo ([4cc3ef2](https://github.com/lynxbase/nsop/commit/4cc3ef2c11af8fe399f92d3ac2a7ac503d739ee5))
- Kill a benchmark call that outlives the timeout ([0413cc8](https://github.com/lynxbase/nsop/commit/0413cc8f61887dcdb4fe220863c6dc07a9b60053))
- Treat a benchmark that prints no result in discovery as skipped ([52ae5a2](https://github.com/lynxbase/nsop/commit/52ae5a26f5917d19d6fb6fc4b1882ddd39fe4991))
- Name the release tag and parent in the git log line ([d737448](https://github.com/lynxbase/nsop/commit/d737448025a372fae7f3f2809b9d85d7e554e55a))
- Check the run kind before creating the bundle directories ([681b03f](https://github.com/lynxbase/nsop/commit/681b03f88848c73029331382e51b9fb31505665f))
- Run benchmarks verbose so stdout noise cannot split result lines ([21a718e](https://github.com/lynxbase/nsop/commit/21a718e4b6cd94f451c7041c66ba002528b4817c))
- Compare the first nightly with its parent release ([5b8f59c](https://github.com/lynxbase/nsop/commit/5b8f59c927277262b11508021f4c1b439d51100a))
- Read the dev proxy target without node globals ([d55fe4e](https://github.com/lynxbase/nsop/commit/d55fe4ee8a987231daa4ed2c5455cad4ca79a4e4))
- Keep api calls in an effect from tracking the loading count ([2e024a7](https://github.com/lynxbase/nsop/commit/2e024a74bf9293ab0f71a5529bfcfeae5b49c031))
- Keep the status chip whole and disable compare for an unknown run ([3644ae2](https://github.com/lynxbase/nsop/commit/3644ae2fa185ce1941972e88b72ce52a8e3c67c5))
- Keep each summary figure next to its unit when the block wraps ([fbb3d5c](https://github.com/lynxbase/nsop/commit/fbb3d5c53bffbced7ee3632e54182461fd75413c))
- Name each run checkbox uniquely when runs share a label ([9a19596](https://github.com/lynxbase/nsop/commit/9a1959602982e5199d35f2278be45ba93d1c895e))
- Match commits against the changelog subject the api returns ([1d16ae7](https://github.com/lynxbase/nsop/commit/1d16ae72002ee6514aaa639e490b7549541e568e))
- Start a new fetch after every caller of a shared one gave up ([2318b00](https://github.com/lynxbase/nsop/commit/2318b000d9e842ee3f118ef345b41000ded41632))
- Set search result rows to the line height of the mockup ([d67f9b8](https://github.com/lynxbase/nsop/commit/d67f9b8a7dad29d89c91420de49bebaac35f89d3))
- Hide the native clear button of the search field ([9ebc40b](https://github.com/lynxbase/nsop/commit/9ebc40b3d5fa30dfb8728cd15fa0c5e94863739e))
- Drop bare benchmark name lines from the output text ([2cc341b](https://github.com/lynxbase/nsop/commit/2cc341bc7b6895120c7593fabd53b3dc61615577))
- Close the tab menu when its tab is clicked again ([c3fff4e](https://github.com/lynxbase/nsop/commit/c3fff4e84b18bf3ddd98651fbd272fe1a92f4b75))
- Name a single history run in the sub-benchmark table ([39d132e](https://github.com/lynxbase/nsop/commit/39d132e48b61befffcee6f097fbef8009f0e4b22))
- Print profile times in the units pprof uses ([3d26057](https://github.com/lynxbase/nsop/commit/3d260570dd3f3cb23431cbac5266a718644000f3))
- Scroll a deep flame graph inside a box of bounded height ([88a2711](https://github.com/lynxbase/nsop/commit/88a2711847191f5ff650052571b95de9c921b423))
- Colour functions new in the diff table by the noise test ([314d328](https://github.com/lynxbase/nsop/commit/314d32867111e953e4a9ae3c6b7549f7a38af681))
- Link query profile functions to the source at the release tag ([1cad632](https://github.com/lynxbase/nsop/commit/1cad632d77313583b77c3aa811e46b000d7014a1))
- Sort the callees of query profiles by value as the API does ([6b47739](https://github.com/lynxbase/nsop/commit/6b477392cdc5b221d5a14dbec9b26fae1213d383))
- Say how to zoom and open the source under the query profile ([3fdf6ea](https://github.com/lynxbase/nsop/commit/3fdf6ea78af2b42ccf6b9966fc5f25410b8830a6))
- Search a benchmark by the test file that declares it only ([98a7de3](https://github.com/lynxbase/nsop/commit/98a7de350e476dbecc5419203dff9752964ba886))
- Match re: filters on names without Benchmark or package qualifier ([5031b82](https://github.com/lynxbase/nsop/commit/5031b823d2d7f99b28dd34f9a365b6dddf1e52d4))
- Resolve a branch name to the run of its newest commit ([895cec3](https://github.com/lynxbase/nsop/commit/895cec3ed4d16c9d28ff627a517fd5255da7800a))
- Send the run log and raw output as downloads unless inline=1 ([4e95c3e](https://github.com/lynxbase/nsop/commit/4e95c3ede21dd8243da439c95ad03afc2f93f8c6))
- Leave functions of test files out of the functions under test ([1e75ea3](https://github.com/lynxbase/nsop/commit/1e75ea3cb079172d57c65190f1a2c271ae4ad50e))
- Take the package of an unqualified std symbol from its file ([bee59ce](https://github.com/lynxbase/nsop/commit/bee59ceaae0da09c88de9eb341bf62b176363680))
- Print a change that rounds to zero as 0.0% without a sign ([cac9bdf](https://github.com/lynxbase/nsop/commit/cac9bdfbb36dcfa64905a5f0aa2ee170240d6935))
- Show two custom metrics and a count of the rest per release row ([90dd262](https://github.com/lynxbase/nsop/commit/90dd262e78540b3a3af8c3c7f99b70a358dcde43))
- Copy the page link from the release title row ([24805d0](https://github.com/lynxbase/nsop/commit/24805d0071ea81469737a23a94a3d3116982c6ac))
- Say why the release name filter is not a valid regexp ([8389f58](https://github.com/lynxbase/nsop/commit/8389f58ba933eb08de5bee530e619f757d8762eb))
- Download the run log from the release screen ([c349a9f](https://github.com/lynxbase/nsop/commit/c349a9f212d853852987e6d9b4bdbba8af3a5db7))
- Say a release tab is empty when no filter hides its benchmarks ([d5b9dd1](https://github.com/lynxbase/nsop/commit/d5b9dd16f7a175ad19c041590e96dde0619308ea))
- Keep the hidden custom metrics text inside the table box ([aad58ad](https://github.com/lynxbase/nsop/commit/aad58ade878373852d7bcabe434465a2a76a2838))
- Keep each go test flag with its value on one line ([0834e9b](https://github.com/lynxbase/nsop/commit/0834e9bb395fedfd987015b7638dff9378405c9e))
- Copy the page link from the benchmark title row ([d8d5edc](https://github.com/lynxbase/nsop/commit/d8d5edca3ca4a9cf0a9e7faf86cb86fbeafd9e34))
- Keep the scroll position when the profile sample type changes ([c18ece4](https://github.com/lynxbase/nsop/commit/c18ece44eb1e9502af2510132970a820e86ab62d))
- Load the profile diff only in the diff view and drop a missing one ([1c685b5](https://github.com/lynxbase/nsop/commit/1c685b56e3bfb8f90b13ce8ae2a4e6fa3d20b6ac))
- Match the profile toolbar of the mockup at 1440 px ([48d3058](https://github.com/lynxbase/nsop/commit/48d305823d0cb6dacb0e3b8e7a70d5e0514c3fe7))
- Fit the profile top table in its box and cut long function names ([50c69b3](https://github.com/lynxbase/nsop/commit/50c69b3220f8bcda9ad2537bab2261fb00d4633b))
- Scroll the source view by whole lines below its sticky header ([9abc822](https://github.com/lynxbase/nsop/commit/9abc8226df43840cea9948ecaa90ed9acbd20cd5))
- Open the first sub-benchmark for a parent benchmark URL ([3c7b126](https://github.com/lynxbase/nsop/commit/3c7b12633df760b36fab6e7190019cc40ce4fa0f))
- Colour flame packages with the mockup palette by weight ([daf5168](https://github.com/lynxbase/nsop/commit/daf5168766813f00230f367f04aff13c2770d4f7))
- Set chart text in 12 px and draw sample dots as in the mockup ([514f425](https://github.com/lynxbase/nsop/commit/514f4250eb0c12414070a43f6fc93e92cf4b1d36))
- Describe cpu samples beyond the wall time as several cores ([6e4f0e5](https://github.com/lynxbase/nsop/commit/6e4f0e52665d57442429e040956feeb8f6c859d8))
- Shorten the profile search placeholder to fit its field ([00a967b](https://github.com/lynxbase/nsop/commit/00a967bf4fae6dfd8d03e0730e7412c79bed8b3c))
- List compare rows of a package from worse to better ([7bedb47](https://github.com/lynxbase/nsop/commit/7bedb47e61f05de377b7fc5fe27d5f9795eeb8d5))
- Keep base empty when comparing the oldest run ([307b1aa](https://github.com/lynxbase/nsop/commit/307b1aa305afe946849010c12dff15ad51fd5260))
- Clear the compare picker error when base or head changes ([c7f6fdc](https://github.com/lynxbase/nsop/commit/c7f6fdcc96391d652f7caee1cc15d5def89f0efb))
- Fall back to sec/op for an unknown compare metric ([29117df](https://github.com/lynxbase/nsop/commit/29117df7c7a8523f48adf9fe714303a20f24bd5e))
- Name commit, tag, version and branch in the any commit field ([33916e5](https://github.com/lynxbase/nsop/commit/33916e572957d573725e821d9150ffc86231db02))
- Drop systems links for suites without runs and explain clickbench ([e3dd75d](https://github.com/lynxbase/nsop/commit/e3dd75d8af725aa59f06c53666e0137bb12017f0))
- Link lynxdb source on systems screens at the release tag ([4c8c126](https://github.com/lynxbase/nsop/commit/4c8c126e660f6d313153533b0895c9d63c451284))
- Stop linking systems files that are not published ([8083d16](https://github.com/lynxbase/nsop/commit/8083d1635cf5a1414f7b1ebb661f26ed1f8c42f9))
- Show the disabled query profile controls as disabled ([c958d57](https://github.com/lynxbase/nsop/commit/c958d570670e2c3c2ccccef8d3777fe423889471))
- Show the disabled download of systems results as disabled ([cc3d8d5](https://github.com/lynxbase/nsop/commit/cc3d8d5bad30f3467c6fa4385ad90f1864ad9bce))
- Open the full output of a run in the browser tab ([e509b1e](https://github.com/lynxbase/nsop/commit/e509b1e61bf46babc46f909a38a29423fedc01a0))
- Print a profile change that rounds to zero without a sign ([adc583b](https://github.com/lynxbase/nsop/commit/adc583b3ccf23d853f455738a76f9f8adc49a09a))
- Print a suite score without a link when the suite has no page ([d82cb19](https://github.com/lynxbase/nsop/commit/d82cb19d1e8c76a902b779868254d1142adfdd96))
- Offer alt-click in flame tooltips only for frames with a link ([68422fc](https://github.com/lynxbase/nsop/commit/68422fc45fc7b822397691a1a57d922bc234e62a))
- Link query profile functions only to their real definitions ([aa8a731](https://github.com/lynxbase/nsop/commit/aa8a7317c439a1d66599cfc7dfebb82402802eb4))
- Run benchmarks with relative out and work directories ([1facf79](https://github.com/lynxbase/nsop/commit/1facf79f2819ef5a94c0e3584cf60c3f5e57cc8b))
- Link the header to the benchmarked repository and the nsop docs ([56f2ff1](https://github.com/lynxbase/nsop/commit/56f2ff158ee5d5f1c590afce0404aee8f2ea7fb4))
- Keep drop-down menus inside the window and scroll them ([c9edef0](https://github.com/lynxbase/nsop/commit/c9edef00b8e78c51971881411c6b5bba2bf3c134))
- Drop the compare picker error on any navigation ([386a0f1](https://github.com/lynxbase/nsop/commit/386a0f14e07c4a27beb291e47bee87d715a2efa7))
- Show only the pickers when compare has a run against itself ([aaf867d](https://github.com/lynxbase/nsop/commit/aaf867dea15d12633566e8fe942a3e6c3fcfae89))
- Let the run picker show a placeholder while no run is chosen ([0849c94](https://github.com/lynxbase/nsop/commit/0849c94360a6fe8415e5e313d725a9d0fb10fb0b))
- Name the empty compare picker choose a run ([f10ae9a](https://github.com/lynxbase/nsop/commit/f10ae9afeb2f77b80a43814c4d7c6055509aa3e4))
- Name only linked suites in the releases footnote ([f03c9dd](https://github.com/lynxbase/nsop/commit/f03c9dd2288e525655925dcc6e073b74ff531714))
- Keep the title row copy button on the line of the last word ([4fe42a7](https://github.com/lynxbase/nsop/commit/4fe42a768406f84326ad5a796e2ae0de9292c22b))
- Keep each flag with its value in the release title command ([7f847e7](https://github.com/lynxbase/nsop/commit/7f847e7eb9bd5b894c759dda5e14b9b6cd94b95d))
- Align the release summary figures when they wrap ([c033b08](https://github.com/lynxbase/nsop/commit/c033b085f86e704622d7ee5d358727461d14cecb))
- Keep the custom metric count on the line of the last metric ([abd3cc4](https://github.com/lynxbase/nsop/commit/abd3cc42dbd6b11ba828ed2588fb95acae4891e5))
- Say in its title that the release csv holds the whole run ([1cafb84](https://github.com/lynxbase/nsop/commit/1cafb84b4a8ac34a1da7e12645f76cbdb16b7dad))
- Scale the base of a profile diff to the head's iterations ([a15c8b8](https://github.com/lynxbase/nsop/commit/a15c8b89235ba4d7a2dfc4cd3a4a8730789cd7c0))
- Treat units per unit of time as rates in compare direction ([5a39232](https://github.com/lynxbase/nsop/commit/5a39232cf6465a8dc20d8204c537f1a0500c8e3f))
- Print the goos, goarch and cpu lines in benchstat output ([bc9c2b8](https://github.com/lynxbase/nsop/commit/bc9c2b8d09aa9dd37e2c80a19ae70a6b47381e93))
- Find the functions under test below the timed loop of a benchmark ([0e99285](https://github.com/lynxbase/nsop/commit/0e9928526f2af7cc85cc6d00d972c6a87ad50d1d))
- Restore the benchmark page scroll position on back and forward ([367fd3a](https://github.com/lynxbase/nsop/commit/367fd3a60d58b4964a7d231bdbc1fb66b99dd849))
- Keep the profile diff view while the base run is not known yet ([fefb7a7](https://github.com/lynxbase/nsop/commit/fefb7a7eba9324a60143ce211824fdffb78a3b66))
- Diff a profile against the newest earlier release that has it ([031722b](https://github.com/lynxbase/nsop/commit/031722b3a89c880ab9b41612be2e22a658a402d4))
- Print history throughput and custom columns in one unit each ([ec1c7dd](https://github.com/lynxbase/nsop/commit/ec1c7dd2c76aae1504548d6095e517ed404e8ebf))
- Start the history chart at the first release with a value ([b833125](https://github.com/lynxbase/nsop/commit/b833125f69cc5d0dd435b7cd26e9b503aea7cea6))
- Place history step labels on one line without overlap ([0285e3a](https://github.com/lynxbase/nsop/commit/0285e3acdca516f38e8716bd0f031e288a46bbee))
- Vary hue and luminance of flame packages and cap the legend at ten ([278d520](https://github.com/lynxbase/nsop/commit/278d520d905ed4e93e89989c046970bfb46b3267))
- Keep the page still when the profile tables change rows ([93b7b55](https://github.com/lynxbase/nsop/commit/93b7b55e015e92938e743324a73f5c14d961cf3a))
- Say when the profile diff scales the base to head iterations ([c5c938b](https://github.com/lynxbase/nsop/commit/c5c938b964df702cce618b4eec3414bc0c98a6a7))
- Print custom sub-benchmark columns as go test prints them ([68471f9](https://github.com/lynxbase/nsop/commit/68471f98f3eb4776de50d6e184c24858d704eb33))
- Treat custom units per unit of time as rates ([f83e0c0](https://github.com/lynxbase/nsop/commit/f83e0c0c2ce7a2705fc845f2b6794eb36b2d3ea8))
- Report an interrupted sync once instead of per file ([91ba661](https://github.com/lynxbase/nsop/commit/91ba6613db91ede2741a7477b24b84b380df3c90))
- Keep a replaced run in a directory store until the import commits ([fc0e43e](https://github.com/lynxbase/nsop/commit/fc0e43ea87344aa4cda9ab6953332b6ae0abf9cc))
- Raise the contrast of the header search hint text ([59d077d](https://github.com/lynxbase/nsop/commit/59d077daffc8fba4b80d2096163b0cef70dac478))
- Set page titles a step above the section headings ([58efb91](https://github.com/lynxbase/nsop/commit/58efb91c38758481e85747a23210796f58b7543c))
- Darken the ratio text in the systems matrix cells ([1031a6d](https://github.com/lynxbase/nsop/commit/1031a6dfdff85ee0a8a382eee611166610943121))
- Set page titles in bold at the size of the section headings ([7f83040](https://github.com/lynxbase/nsop/commit/7f83040ca7a92ce4f8f149889a07104218b46493))
- Open benchmarks of a module's root package ([b30b516](https://github.com/lynxbase/nsop/commit/b30b516dfe3130ac038e98c8d0d450653dcf73bc))
- Set the start page title like the other page titles ([5912d88](https://github.com/lynxbase/nsop/commit/5912d887671354883c83de4e16d0e44669fafec1))
- Leave the compare interval empty below six samples ([996bb15](https://github.com/lynxbase/nsop/commit/996bb15387935f1a78678f21f3637e1b46de6483))
- Name the root package (root) instead of a dot ([918689c](https://github.com/lynxbase/nsop/commit/918689c2dc3199641dc9539d23fca0b622c19b49))
- Keep the search filter examples on one line ([ef0f2e1](https://github.com/lynxbase/nsop/commit/ef0f2e13f8ec89bef7f74afd4f67a481722224e9))
- Show the repository on the Releases list as plain text ([769a248](https://github.com/lynxbase/nsop/commit/769a2480ed35831458d29401bce7996ec6ede1c7))
- Print the interval of a median the same way on every page ([7c7e57c](https://github.com/lynxbase/nsop/commit/7c7e57c42bc18162808fe815702626148779a88f))
- Name the root package by its module path in benchstat text ([466658e](https://github.com/lynxbase/nsop/commit/466658eb4daf81dbb5b7f322045469b6b7e0b64d))
- Give results imported with --tag or --commit a version ([f38ce99](https://github.com/lynxbase/nsop/commit/f38ce992675a8c527019d0c39ad02713d1291495))
- Give openapi.yaml an etag from its content ([aacec8e](https://github.com/lynxbase/nsop/commit/aacec8e17502fb3da6e7b7f9191fc24ee1574e32))
- Send null for github links of a repository without a github name ([42a8387](https://github.com/lynxbase/nsop/commit/42a83878320fc3ca84ee878dc47c466f08140608))
- Order runs of different repositories that a ref names by date ([1e1c32c](https://github.com/lynxbase/nsop/commit/1e1c32c064cf8b6ad87f4b4d343281c256bbca11))
- Send null as the source of log text before the first event ([aaddbdd](https://github.com/lynxbase/nsop/commit/aaddbddc5fc2bfc4170909368633754ee6c72f45))
- Accept the sample types of the profile view in pprof downloads ([8f2ade0](https://github.com/lynxbase/nsop/commit/8f2ade02fd758ef33a4865f5ad09c3d9d1c252ee))
- Check a request before answering 304 to its etag ([f828a9c](https://github.com/lynxbase/nsop/commit/f828a9cde6dcfd3d688d3d5a31cc908a087a19e5))
- Answer 405 with allow for a wrong method on an api path ([bf04617](https://github.com/lynxbase/nsop/commit/bf0461748504f585f7668ee94006a941ac65a8b4))
- Answer 400 to the systems scope and stop listing suite filters ([59854fb](https://github.com/lynxbase/nsop/commit/59854fb05f99f2b80545182c4254f983ac457c27))
- Write list indexes of json type errors in brackets ([21969ae](https://github.com/lynxbase/nsop/commit/21969aee3630f847ae47e650c0593f45e55ab553))
- Name the fastest system of a query after sorting its rows ([4b5af76](https://github.com/lynxbase/nsop/commit/4b5af766d4f32fd92ca3bf1b7790fd79774b1413))
- Match re: in suite query search with regard to case ([6fbabbd](https://github.com/lynxbase/nsop/commit/6fbabbd17823b729b6a51f375a4deed02b6be7cb))
- Wrap long query texts clear of the copy button ([ae8d739](https://github.com/lynxbase/nsop/commit/ae8d739489c0e3809eaf8fefe2a1334fab63e813))
- Highlight re matches of suite queries with case ([60afe62](https://github.com/lynxbase/nsop/commit/60afe6235baf4eb2c0f1a2db92730308c8eae2e3))
- Write the reason a suite answer is missing as a sentence ([329af5a](https://github.com/lynxbase/nsop/commit/329af5a1ccebc4553d9a6dadc2b9a16cf3522007))
- Draw a failure reason on a plain grey track ([4ff8c7f](https://github.com/lynxbase/nsop/commit/4ff8c7fe26c2d97e5475444faa1e29876670133a))
- Show the place inside each suite cell of the Releases table ([fe8b019](https://github.com/lynxbase/nsop/commit/fe8b01945b1128e0ec17940bf606548872e9fba6))
- Give suite links repo by the rule of every other page ([08f02e6](https://github.com/lynxbase/nsop/commit/08f02e62a18de1bbb36e341f2305dd06b7d5ce6f))
- Keep a lone chart of the Query screen in its half ([4f3f7e1](https://github.com/lynxbase/nsop/commit/4f3f7e1ae545f8a171175c225bcf8ccf1a27e9c4))
- Place the chart's reference label clear of the point values ([3d2c346](https://github.com/lynxbase/nsop/commit/3d2c346322d8422ffb9b5648e287ad95711961fb))
- Count the systems the Systems screen shows in its title ([23b26b2](https://github.com/lynxbase/nsop/commit/23b26b2f1b49767e206bbb106da014f69037f975))
- Keep the Systems filter rows when a choice has no result ([79559d5](https://github.com/lynxbase/nsop/commit/79559d5219bb41cf11a02689e91261c134d97911))
- Name a machine's spec once when its label already holds it ([c7b8c8c](https://github.com/lynxbase/nsop/commit/c7b8c8cd9d9447608deb9b63c3b3282b143464d1))
- Count named queries instead of giving them as a range ([5d8e21b](https://github.com/lynxbase/nsop/commit/5d8e21bf99d20c55a0f85d569608e742a65336e3))
- Answer 400 to an uploaded result.json that is not JSON ([e8711a4](https://github.com/lynxbase/nsop/commit/e8711a4693ee364211e995221efb1e149dbb8da6))
- Refuse an upload whose only directory holds no result.json ([0110bf6](https://github.com/lynxbase/nsop/commit/0110bf6af2bb1401682f95d08b0b181f9bd67196))
- Refuse an upload archive whose entries collide ([df939fd](https://github.com/lynxbase/nsop/commit/df939fd5866326bcf5856f21b010fc3b9f21eff7))
- Refuse a cut upload archive as invalid ([edd2233](https://github.com/lynxbase/nsop/commit/edd22334d171ec65e00345719b4329358da5f33c))
- Refuse result times too large for a finite score ([5689ce9](https://github.com/lynxbase/nsop/commit/5689ce9c4f29cea2550a9b9ec66fb4edd6c38608))
- Leave out a stored result whose times cannot be scored ([bddbcf4](https://github.com/lynxbase/nsop/commit/bddbcf4b99dd6eae02bef602c5050f16c3762ccc))
- Leave out second row load and storage that no result can ratio ([450c6a7](https://github.com/lynxbase/nsop/commit/450c6a746e9f90aa68fb6bb901f9ab6cc3d459a4))
- Key the profile caches of suite results by module ([741785c](https://github.com/lynxbase/nsop/commit/741785c67f30a7eba1ec4608028c242cc0d2a62c))
- Unset the harness protocol variables that nsop does not set ([f422eee](https://github.com/lynxbase/nsop/commit/f422eee4dae612cc6a2c49a1ea0c5b57c855501f))
- Leave out what the harness writes in files/ besides regular files ([73608bf](https://github.com/lynxbase/nsop/commit/73608bf58940de2e93836ffbacd1fccdc664010e))
- Store uploads of suite results one at a time ([af16459](https://github.com/lynxbase/nsop/commit/af16459dc8804ba6c05afae7e9e87f8c124e967a))
- Answer 404 for a result file that links out of the store ([27419c1](https://github.com/lynxbase/nsop/commit/27419c1c81f9ef5879ea6d0ef8dd43f0bc3724c1))
- Keep the head and tail of harness output in the log ([692241b](https://github.com/lynxbase/nsop/commit/692241b382220f258872a07f7825d3bb72c1f63d))

### Refactoring

- Return nil values with store read errors ([0d53562](https://github.com/lynxbase/nsop/commit/0d53562611a799e6976ac11d4dae3c2d71826eb7))
- Name the sources directory of a bundle ([272cab9](https://github.com/lynxbase/nsop/commit/272cab9f624201025f86ed23e45b6976be08b520))
- Look up history medians through one benchmark helper ([1a552cf](https://github.com/lynxbase/nsop/commit/1a552cf251e483ed579015c9c2add6909eebe9a1))
- Call the api client directly in the search page effects ([2976c70](https://github.com/lynxbase/nsop/commit/2976c705b882687df0aaec1034a7d29d0e6741e9))
- Call the api client directly in the compare page effects ([c5cdf2b](https://github.com/lynxbase/nsop/commit/c5cdf2be23910be776a8441f32babb340d8f83c9))
- Call the api client directly in the benchmark page effects ([102473f](https://github.com/lynxbase/nsop/commit/102473f99a8219bf97949daf3ce8fe01e35c4e42))
- Move the ratio formatter into the shared formatters ([22fc82c](https://github.com/lynxbase/nsop/commit/22fc82c2e010a4904f0d46f101aa06ade8b5e3ff))
- Move the systems and query screens into components ([d6b20ba](https://github.com/lynxbase/nsop/commit/d6b20ba21b177bffb773fa096a0072c1114c798b))
- Declare suites in nsop.yaml instead of nsop.toml ([492def9](https://github.com/lynxbase/nsop/commit/492def95ab51cd02dcd2090917123fc22d169501))
- Move the environment identity into the model ([b6dadb5](https://github.com/lynxbase/nsop/commit/b6dadb56150954555735123c1c54a5fa2adf9e6e))

### Documentation

- Add product description and design mockups ([857e4a6](https://github.com/lynxbase/nsop/commit/857e4a685ed80e0f58ec7e96c775acab9bbbf630))
- Describe the architecture ([a44df2d](https://github.com/lynxbase/nsop/commit/a44df2db3ab552034867b3ef77612a4f13606817))
- List the importer and catalog packages in the code layout ([e8a769d](https://github.com/lynxbase/nsop/commit/e8a769d45d8095af1e24d49511560d81b2ab4383))
- Show the package in the short name of a function link ([fdc9060](https://github.com/lynxbase/nsop/commit/fdc90600090f9025e4a0ff6f171078743f284776))
- List the base parameter of the benchmark route ([0e53cf8](https://github.com/lynxbase/nsop/commit/0e53cf8fc12068d2053b5765a7f7ebb306c6334a))
- Add a readme with build, run, import and serve commands ([f18b5a8](https://github.com/lynxbase/nsop/commit/f18b5a84b30ab4d648ec35c9e14b63de18d0f466))
- Describe how nsop works, the store layout and deployment ([0a0fa01](https://github.com/lynxbase/nsop/commit/0a0fa010b7b5248889338721fa0a3bd4aab32133))
- Show the nsop mark in the readme ([b476154](https://github.com/lynxbase/nsop/commit/b4761543e2c09b905e27a05b62d410af75fd1089))
- Present nsop as a tool for any go project ([d528588](https://github.com/lynxbase/nsop/commit/d528588701cd4cd5aec5c4162bb3a04ee53d2c3c))
- Name the systems screens as the lynxdb-specific part ([6db1c26](https://github.com/lynxbase/nsop/commit/6db1c26cc312f7c460a6d1aaf7f6a2820c823026))
- Shorten the readme to a two sentence summary and a quick start ([8667da8](https://github.com/lynxbase/nsop/commit/8667da8aeaf472f52085d42dbb2178a92203524c))
- Say which repository addresses the runner accepts ([599ba47](https://github.com/lynxbase/nsop/commit/599ba473aeb0b95974b1b74b71e0fb58d067ae99))
- Describe versions, the release workflow and the repository setup ([ff1e22a](https://github.com/lynxbase/nsop/commit/ff1e22a0e1f6e35d269f6d09c0b3145101f12324))
- Add a contributing guide ([a42ff5e](https://github.com/lynxbase/nsop/commit/a42ff5e12d2830bb8fdd8ed391de56ace8c43fbb))
- Build and develop with mise and describe the releases ([1196f77](https://github.com/lynxbase/nsop/commit/1196f771e4fe46e1e6bc799f1df7ce53e5c85cb7))
- List the version command, buildinfo and tools in the code layout ([161bb89](https://github.com/lynxbase/nsop/commit/161bb89ee0726897cad671740cb08a00bfc275d3))
- Record the unreleased changes in the changelog ([5e500a7](https://github.com/lynxbase/nsop/commit/5e500a760ef397fdc5509481527e0b7372b74011))
- Show the interface in the readme with a recording ([6e8ea28](https://github.com/lynxbase/nsop/commit/6e8ea2808943b19e886328795a74857b42a3646d))
- Describe stores in s3, complete runs and change detection ([9d4db85](https://github.com/lynxbase/nsop/commit/9d4db8522342451c7370bfab22dfbd74f379df28))
- Describe how imports replace runs in a directory and a bucket ([caedd9b](https://github.com/lynxbase/nsop/commit/caedd9b2d8b06a47f8b442da41edc2d781cbd36e))
- List sync among the commands in the code layout ([3b3bb36](https://github.com/lynxbase/nsop/commit/3b3bb3615f7f6d4364d52971def132d5785d0900))
- Say what the s3 store has been tested against ([06670a3](https://github.com/lynxbase/nsop/commit/06670a3eec3bbafe4edf2e90581ff7f37c8c8626))
- Regenerate the changelog ([29c15a3](https://github.com/lynxbase/nsop/commit/29c15a39c02c7f71f47606ed465e7fd99266a990))
- Update the mockups with repositories ([f3820ea](https://github.com/lynxbase/nsop/commit/f3820eab97235289fec61f42dd521c7565f91c40))
- Describe the suites switch of the dev server ([defb5bf](https://github.com/lynxbase/nsop/commit/defb5bf7b11032c39444a7fe271c6b63a55da491))
- Describe repositories and the repo parameter ([54a9a94](https://github.com/lynxbase/nsop/commit/54a9a94ae0add2f00cfdb3dd152425cf4726eb50))
- Add suite examples with published clickbench and jsonbench results ([4357693](https://github.com/lynxbase/nsop/commit/4357693d505f68f5761055685b6f8a4d18777f8c))
- Specify suites, their formats, store layout, commands and api ([22a6dac](https://github.com/lynxbase/nsop/commit/22a6dac251bbad7f1539396c3962d0a28d13a5ed))
- Link the suite specification from the readme and architecture ([1e16714](https://github.com/lynxbase/nsop/commit/1e1671442e1e759ad2230649bc47db39c2a64063))
- Match the suite spec to the empty systems page and slugs ([1142f69](https://github.com/lynxbase/nsop/commit/1142f6984d1d0135d88370fe7640d02490e2ea8a))
- Describe the repository chooser, In select and Compare's select ([306455a](https://github.com/lynxbase/nsop/commit/306455a27ba520c9216c2ad8a3709512b2acf7d3))
- Say that the server describes itself at llms.txt ([43ef415](https://github.com/lynxbase/nsop/commit/43ef415fa9d9a97e3d8afd5ed6f24b5bbdc93e9d))
- Point to openapi.yaml as the api reference ([b6852ee](https://github.com/lynxbase/nsop/commit/b6852ee64e32f9d1d87a7f3567f5d5757ee22a61))
- Describe nsop.yaml and how its values are typed ([84cf67b](https://github.com/lynxbase/nsop/commit/84cf67bd5e5d60ecacf7e878147b19a99710514d))
- List the stored file and benchmark downloads in llms.txt ([680b5a6](https://github.com/lynxbase/nsop/commit/680b5a6d691b9dd8fe398ba25871f06fced536b7))
- Say that flame graph children sort by the larger of v and bv ([e2acb48](https://github.com/lynxbase/nsop/commit/e2acb48838c78eb9eff328b89f72549452117f35))
- Say that search uses a failed run when no run has results ([cc8cffa](https://github.com/lynxbase/nsop/commit/cc8cffa87c2ccc4302c50eedab20384e99f4068d))
- Say that a commit run compares with a release at an earlier commit ([e394bb1](https://github.com/lynxbase/nsop/commit/e394bb17ef9fa8d58722733a69bdf4fad31df092))
- Say that a run's deltas are in sec/op and where the others are ([8688854](https://github.com/lynxbase/nsop/commit/8688854bcf54aca50914c84f0f5a1858e8196c0d))
- Tell agents how to read suite results in llms.txt ([0e46eae](https://github.com/lynxbase/nsop/commit/0e46eaefff7445a60a74512b2601ca3e744178ef))
- Link the systems and query pages in llms.txt ([002e934](https://github.com/lynxbase/nsop/commit/002e93428938b527f2f623e3e8e4e4d17d733866))
- Describe the suite screens as they draw from the API ([8ea4ac4](https://github.com/lynxbase/nsop/commit/8ea4ac4a8d764cb8ed500c4c59d722c9a04fe1e0))
- Place run suites and the repo parameter as the server does ([2052e86](https://github.com/lynxbase/nsop/commit/2052e86b60145b6b109d353e3ccd936760ba5b12))
- Describe the sample types of the Query profile ([31f07a0](https://github.com/lynxbase/nsop/commit/31f07a0aeeeb5943e38ea5eadd913865246a7fd9))
- List version and type of the Query page in llms.txt ([673d31e](https://github.com/lynxbase/nsop/commit/673d31e2a949ec2e70a30000779f7a1a3a7e542c))
- Describe suites as they are without the order of the work ([f775c17](https://github.com/lynxbase/nsop/commit/f775c1723302eced6f992ed5eb9f7613f2d09349))
- Name the processes a stopped harness can leave running ([c4d6b8a](https://github.com/lynxbase/nsop/commit/c4d6b8a1d01c882d0316157bd311cc7bcedaeb75))
- Regenerate the changelog ([2261c7a](https://github.com/lynxbase/nsop/commit/2261c7acd756eac4e6590e6c1bf273cfb72584aa))
- Describe the installer and the download site ([0272b4d](https://github.com/lynxbase/nsop/commit/0272b4d465c67ff570a79c08c353e2e29a78aeed))
- Cut the README to a quick start and move the guides to docs ([7fd3f42](https://github.com/lynxbase/nsop/commit/7fd3f4284ef1bbc62601be7374bdcf7506f46feb))
- Tell agents in llms.txt how to install the nsop command ([1a4ab4f](https://github.com/lynxbase/nsop/commit/1a4ab4f75e995e8e28acae8644cc28f055055dbb))
- Say that the download site workflow starts from a tag ([5bb543e](https://github.com/lynxbase/nsop/commit/5bb543e013dd79085c221161f9678fe594901d5f))
- Describe the newest 100 runs the server serves and its memory ([9c011e9](https://github.com/lynxbase/nsop/commit/9c011e93e4f4ee7a22c35978b769c51aa5e98b6e))

### Testing

- Check statistics and text output against benchstat ([bcf1be0](https://github.com/lynxbase/nsop/commit/bcf1be02e35c96ffee23faf41c4c1ad481005bb9))
- Add search benchmark over a synthetic run ([f04c4d2](https://github.com/lynxbase/nsop/commit/f04c4d22ea93717f7e7a8cb4aecdb9540c099602))
- Check nulls and empty arrays of the api responses ([7cff950](https://github.com/lynxbase/nsop/commit/7cff9504b4cf525aea6439a78a5a4db4aa781c44))
- Show a run once its run.json arrives after the change token ([55a017c](https://github.com/lynxbase/nsop/commit/55a017caec49119f628237e3d4ccd755a85fbddb))
- Benchmark ref lookups and the run list over 20 repositories ([bb5497f](https://github.com/lynxbase/nsop/commit/bb5497f39387f469b1a6784c1d5119409ba0fdc9))
- Check suite examples, imports, validation and matching ([f652f87](https://github.com/lynxbase/nsop/commit/f652f875313ceba6c4f4583707d620dd0f2fded6))
- Check the paths and cli flags that llms.txt names ([c1a1fe7](https://github.com/lynxbase/nsop/commit/c1a1fe75954c7ccda07629627b1c7a13bb04e1cb))
- Check routes and answers of the server against openapi.yaml ([ce87c9a](https://github.com/lynxbase/nsop/commit/ce87c9a59db8e04baed3adc78cf4de338d20b976))
- Check the openapi.yaml path that llms.txt names ([cf0fe86](https://github.com/lynxbase/nsop/commit/cf0fe868c73adb577fa530dab099e7535713b1e4))
- Read the nine-system suite results from testdata ([fbfd972](https://github.com/lynxbase/nsop/commit/fbfd9724f45624fb2384b7d82e638d45bfb093d7))
- Serve suite result files and query profiles from a bucket ([da64bec](https://github.com/lynxbase/nsop/commit/da64bec06fd6fa8dfb1927766823f071f5f9c720))
- Run the installer against a download site on the disk ([b1a8acf](https://github.com/lynxbase/nsop/commit/b1a8acfcbbf7638006e2c1e3847759b9431631e3))

### Build and Tooling

- Ignore build output and local data ([595a8e7](https://github.com/lynxbase/nsop/commit/595a8e7f26f8f378db2be4a8cacad90e39032249))
- Add command skeleton ([4d347fe](https://github.com/lynxbase/nsop/commit/4d347fe89c6519489f0a5be6866ad284e7bc6680))
- Add makefile ([49ade89](https://github.com/lynxbase/nsop/commit/49ade893cf462d45022d70211d6339d3cad4573e))
- Add go-moremath required by benchmath ([0747fdd](https://github.com/lynxbase/nsop/commit/0747fddbd01bb0b297fd78ce9743e43fafde1475))
- Record design hook exceptions for the mockups ([0cddd58](https://github.com/lynxbase/nsop/commit/0cddd58dc605fa4be4e219f7d580e5ba9e5f5529))
- Scaffold the sveltekit single-page app in web ([b1cca31](https://github.com/lynxbase/nsop/commit/b1cca31868641dea5e426c470cd5e86a34fc8565))
- Keep generated files and the mockup stylesheet out of prettier ([3c92761](https://github.com/lynxbase/nsop/commit/3c92761dcc4b1c4000fd6bc73a4f316ef8169b48))
- Format the web sources with prettier ([4b01c62](https://github.com/lynxbase/nsop/commit/4b01c624d4912f1beffd980a33fc1d553c8b018b))
- Add a make target that checks, lints and tests the web app ([652e844](https://github.com/lynxbase/nsop/commit/652e8443ebbc009130309aeb800162cd373a9013))
- Tidy go.mod ([67e81e7](https://github.com/lynxbase/nsop/commit/67e81e74e0cde9252ec08298fb479905e6beba07))
- Read the dev proxy target from NSOP_API ([49e3d8b](https://github.com/lynxbase/nsop/commit/49e3d8be25cfc1291f7a93740a0df17e5087afa8))
- Replace the makefile with mise tools and tasks ([f1bd898](https://github.com/lynxbase/nsop/commit/f1bd898646bf348f7d86af964337c04117585c07))
- Lint the go sources with golangci-lint ([735acee](https://github.com/lynxbase/nsop/commit/735aceed6c24ea86eb0fa21c99227db33cb54cd5))
- Add editorconfig ([0800892](https://github.com/lynxbase/nsop/commit/0800892b0bafd4a7f4a24c69be474d8d067a8abb))
- Name the web app build after its commit ([e657ae8](https://github.com/lynxbase/nsop/commit/e657ae851bb940f3a66bb8b2500c978ab550c3bf))
- Build release archives and the container image ([0c01130](https://github.com/lynxbase/nsop/commit/0c01130fb99e9a9a1dd6c7207d00da21204960cd))
- Write release notes from the commit subjects with git-cliff ([17f0ff0](https://github.com/lynxbase/nsop/commit/17f0ff07868ffc33643efd3cf28d8efe751af78a))
- Check pull requests and main with a ci workflow ([30290eb](https://github.com/lynxbase/nsop/commit/30290eb48dd224e77e7bb5c5e77ed6d90a023917))
- Release a pushed version tag from a workflow ([bcc7d9f](https://github.com/lynxbase/nsop/commit/bcc7d9f1992fa52c74541f07d51d4985cfab7d5f))
- Keep tools, actions, modules and images current ([e4ef245](https://github.com/lynxbase/nsop/commit/e4ef24503fbbf5ae9f32932912528f305005883f))
- Apply the repository settings releases rely on with a script ([1a416db](https://github.com/lynxbase/nsop/commit/1a416dbbc1e288a900553568a974f61a148bc7bc))
- Tidy go.sum ([782f33b](https://github.com/lynxbase/nsop/commit/782f33b26d3fe6089a776f45bfda89744c1b30e1))
- Run the go lint tasks after the web install finishes ([b4a8581](https://github.com/lynxbase/nsop/commit/b4a858181c967dac35ce74600333df22c74c02e6))
- Exempt the repository chooser mockup from the design hook ([2a74c80](https://github.com/lynxbase/nsop/commit/2a74c802ba4062bb00e709eb4ce0703e60c75d28))
- Remove the suites fixture and its dev server switch ([0507fe7](https://github.com/lynxbase/nsop/commit/0507fe71b80fab13b730359596dc625dd4329f95))
