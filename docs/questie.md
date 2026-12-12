# QuestieDB Forever copy

We keep and publish our own copy of QuestieDB's data for WoW: Forever, so a player who does not have Questie installed still gets quest data (who starts and ends a quest, where, what the objectives are, and which NPCs, objects and items drop what).

It is a **separate release, `questie-forever-<QuestieDB version>`, licensed GPL-3.0**. It is never part of a `dataset-<build>` release, and it is not covered by the dataset's CC BY-SA 4.0 licence.

## Why it is separate

QuestieDB (https://github.com/Questie/QuestieDB) is published under the GNU GPL version 3, with its own licensing notes (`QUESTIEDB-LICENSE.md` in each release). The dataset is CC BY-SA 4.0 (`LICENSE-DATA`) because it includes Everloot's share-alike data. The two licences set different terms on a combined work, so we do not combine them in one artifact. Keeping them apart means:

- the GPL data carries the GPL, the credit and a link to the exact upstream source, in its own release;
- the CC BY-SA dataset stays free of any GPL data (README: "forever-db's GPL tables are not included in the dataset", and the same holds for QuestieDB);
- a consumer chooses to read the QuestieDB copy, and then takes its licence with it.

The code in this repository that decodes the data (`internal/questiedb`, `cmd/wowc-data/questie.go`) is ours and MIT, like the rest of the code. It copies no Questie Lua code: the data tables and meta files of the QuestieDB release are read as text and never run.

## What is published

Release tag `questie-forever-<version>` (for example `questie-forever-1.1.11`). Assets:

- `questie-forever-<version>.tar.zst`: a folder `questie-forever-<version>/` with the Parquet tables, `manifest.json`, `LICENSE`, `NOTICE` and `QUESTIEDB-LICENSE.md`.
- `manifest.json`, `LICENSE`, `NOTICE`, `QUESTIEDB-LICENSE.md`: the same files, separately.
- `diff.json`: the release diff against the previous `questie-forever-*` release (below). Releases made before the diff existed (1.1.11) do not have it.

The files:

| file | what |
|---|---|
| `LICENSE` | the GNU GPL version 3 text, as QuestieDB ships it (`gpl-3.0.md`) |
| `NOTICE` | the credit (QuestieDB's TOC `Author` line, verbatim), the exact upstream source (tag, commit, source link, download URL and its sha256), and what we changed |
| `QUESTIEDB-LICENSE.md` | QuestieDB's own `LICENSE.md` of that release |
| `manifest.json` | `license: "GPL-3.0"`, the upstream tag, commit, asset and contract, `contract_known`, what upstream's `release.json` said (`release_json`: its contract numbers, the Forever zip's sha256 and the changelog), a sha256 for every table and every other file, and each table's source with its licence |

`wowc-data questie-verify <dir>` checks the manifest against `schemas/questie-manifest.schema.json` and recomputes every sha256. Without Go, `shasum -a 256 <file>` against the `manifest.json` entry does the same.

## Tables

Parquet, zstd, sorted by their key, the same writer as the dataset's tables. Spawns are `{area_id, ui_map_id, x, y}`: QuestieDB stores places by area id; `ui_map_id` is that area's UI map from `areas` (null when it has none), and `x`, `y` are percent (0 to 100) of the map.

- `quests` (key `id`): `name`, `quest_level`, `required_level`, `required_max_level`, `required_races` and `required_classes` (bitmasks, 0 for any), `zone_or_sort` (a positive area id or a negative quest sort id), `starter_npcs`, `starter_objects`, `starter_items`, `ender_npcs`, `ender_objects`, the links `pre_quest_single`, `pre_quest_group`, `exclusive_to`, `next_quest_in_chain`, `parent_quest`, `child_quests`, `breadcrumbs`, `breadcrumb_for_quest`, `source_item_id`, `required_source_items`, `objectives_text`, the objectives `objective_npcs`, `objective_objects`, `objective_items`, `kill_credits` (a name and the NPC ids that count) and `area_objectives` (objectives that are a place on the map: kind `trigger_end` or `extra`, text, spawns).
- `npcs` (key `id`): `name`, `sub_name`, `min_level`, `max_level`, `rank`, `friendly_to_faction`, `npc_flags`, `spawns`.
- `objects` (key `id`): `name`, `spawns`.
- `items` (key `id`): `name`, `required_level`, `npc_drops` (NPC ids that drop it), `object_drops` (object ids that contain it).
- `areas` (key `area_id`): `ui_map_id`, `zone`, `sub_zone`, `parent_area_id`: the area to UI map table, with a subzone's parent zone.
- `npc_flag_bits` (key `bit`): `name`, `bit`: the numbering of `npcs.npc_flags` in this release (Forever numbers its flags the classic way: vendor is 4, trainer 16), read from the release's own enum.

Field numbers are never hard-coded as the truth: the decoder reads them from the release's `src/meta/*Meta.lua`. A numbering that moves is followed; a field the decoder needs that is gone fails the build.

## The decoder

`internal/questiedb` reads `QuestieDB_Forever.toc` of the Forever zip that QuestieDB attaches to each GitHub release (`QuestieDB-<version>-Forever.zip`; `QuestieDB-Forever.zip` before 1.0.11; the data is in the zip, not in a repository checkout). The TOC header names the contract; rows are `## X-<Type>-<id>-<field>[-<chunk>]: <base64 CBOR>` lines, long values are announced by a `~N~` line and sent in N chunks, and a row's scalars are in field `S`, stored as a map of the filled fields or as a positional list.

- A flavor other than Forever, a TOC that is not baked, a missing meta file or field, a missing Forever `npcFlags` table, a missing area table, a missing GPL text, more than 10% of values that do not decode, or most quests without a name, each fail the build with `QuestieDB format not recognised: ...`.
- Nothing is read from a player's machine: the only inputs are QuestieDB's public release files.

### What the contract number means

QuestieDB's `X-Contract-Version` (and `contractVersion` in its `release.json`) is the version of its **Lua consumer API**, the one addons ask for with `GetLibQuestieDB(contract, addonName)`; it is not a storage-format version. Contract 6 (QuestieDB 1.1.12, upstream ADR 0017, "consumer contracts and deprecation") added that call and a deprecation layer and left the baked TOC rows as they were. Upstream also publishes `minSupportedContract` (the oldest consumer contract a release still answers) and `plannedMinSupportedContract` (the floor it announces next), and lists deprecated names in its root `deprecations.lua`.

### Decode, then verify

So the number does not gate the decode:

- **Below `MinContract` (4)**: refused by number (`unsupported contract N`). Nothing is decoded.
- **4 to `NewestKnownContract` (6)**: known; decoded and checked.
- **Above 6**: decoded with the same decoder and published only if every check passes (the format checks above, the count check and the release diff). The run summary, the release notes and the manifest carry a warning, and the manifest says `contract_known: false`. A real format change still fails, through the decoder's own format errors or the diff. Once a newer contract has been looked at, raising `NewestKnownContract` makes it known.

### Supported versions

Every stable Forever release of contract 4 and up is read. That is QuestieDB 1.0.7 onward: releases 1.0.2 to 1.0.4 are contract 2 and 1.0.5 is contract 3, below the supported range, and 1.0.6 (contract 4) does not decode, since it predates Forever's own NPC flag numbering (`KnownUndecodable`). A contract is dropped only by a deliberate change, and only once it is more than 12 months old and upstream's `minSupportedContract` is above it. The weekly back-catalog job (below) keeps this true.

### The release diff

Each release is compared with the last published `questie-forever-*` release, read back from that release's `.tar.zst`. Per table (`quests`, `npcs`, `objects`, `items`, `areas`), rows are matched by id and counted as added, removed, changed or unchanged; a column the previous release did not have is listed, not compared. The run fails, publishing nothing, when a table:

- loses more than **20%** of its rows (`MaxRemovedPercent`), or
- has changed plus removed rows above **25%** of its rows (`MaxChurnPercent`), plus **50 rows for each line of the release's changelog** in `release.json` (`ChurnRowsPerChangelogEntry`), and never above **50%** whatever the changelog says (`MaxExplainedChurnPercent`). Below 10 changed plus removed rows the limit does not apply.

Why these numbers: across the 23 pairs of consecutive Forever releases from 1.0.7 to 1.1.13, the largest share was 15.7% (`npcs`, 1.1.3 to 1.1.4) and most are under 9%; 1.1.11 to 1.1.13 was 3.5% of quests, 5.8% of NPCs, 2.5% of objects, 0.2% of items and 0% of areas. A misdecode (a field read from the wrong place) changes nearly every row. 25% leaves room for a large release, the changelog allowance for a larger one, and 50% is never explained.

The diff is in the release notes, in `diff.json` and in the run's step summary. The count check (each of `quests`, `npcs`, `objects` and `items` has rows and is within 20% of the previous release's count) still runs first.

## When

The `questie` workflow has three jobs. Manual dispatch runs one of them (`job`: `release`, `canary` or `backcatalog`; `version` for the release job).

**`release`**: daily (05:41 UTC), on dispatch and on a push to `main` that touches the decoder, the scripts or the workflow. One at a time.

1. `wowc-data questie-check` asks QuestieDB's GitHub releases for the newest stable release (a plain `vX.Y.Z` tag that has a Forever zip: not a draft, not the rolling `preview` prerelease), and our releases whether `questie-forever-<version>` is published with all its assets. It stops when it is.
2. `wowc-data questie-build` reads the release's **`release.json` first** (contract numbers, each flavor's zip with its sha256, the changelog), downloads the Forever zip it names and checks its sha256 and size against it, decodes it, checks that the TOC's contract, commit and version match `release.json`, runs the count check and the release diff, then writes the release folder, `NOTICE` included, `diff.json` and the notes, and verifies the folder against its own manifest.
3. `scripts/questie-publish.sh` packs it and runs `gh release create`, then checks every asset is attached. A release with the tag but missing assets (a publish that stopped halfway) is deleted and made again.

**A failure publishes nothing.** A decode failure, a failed count check, a failed diff or a failed verification fails the run red before the publish step, and the previous release stays current. A QuestieDB format change is therefore caught here, in CI, and not on a player's machine.

**`canary`**: daily, beside the release job. `wowc-data questie-canary` decodes upstream's `preview` pre-release (the build of its master branch) with the same decoder, checks and diff against our newest release, and **never publishes**. It also compares the preview with the newest stable release: a move of `contractVersion`, `minSupportedContract` or `plannedMinSupportedContract`, or a change to `deprecations.lua` between the two commits, is an upstream signal. A failure or a signal is the early warning that the next stable release needs a look.

**`backcatalog`**: weekly (Mondays, 04:23 UTC) and on dispatch. `wowc-data questie-backcatalog` downloads every stable Forever release from 1.0.2 on, decodes each (`release.json`, sha256, decode, counts) and writes a pass/fail table to the step summary. It publishes nothing. A release of a supported contract that fails, and is not one known never to decode, is a regression; a release that cannot be downloaded fails the run but is not a decode result.

`make questie-dryrun` runs the release job on a machine, in the same order, without publishing; it needs the network and `zstd`. `wowc-data questie-canary -out <dir>` and `wowc-data questie-backcatalog -out <dir>` run the other two the same way.

## The upstream-change issue

Each job keeps **one** open issue labelled `questie-upstream-change`, titled `QuestieDB upstream change (<job> job)` (`stable`, `preview`, `backcatalog`): never one a day. `scripts/questie-issue.sh` runs after each job:

- the job failed a check, or (the canary) an upstream signal moved: the issue is opened, or its body replaced;
- the job is green: an open issue is closed, with a link to the green run;
- the job failed outside its checks (the publish step, a download): the issue is left as it is.

The body is a short summary and a fenced `json` block, the job's report:

| field | what |
|---|---|
| `job` | `stable`, `preview` or `backcatalog` |
| `ok` | the checks passed |
| `version`, `tag` | QuestieDB's version (`1.1.13`, or `1.1.13-dev.cca5535` for the preview) and the upstream tag |
| `contract`, `contract_known` | the contract, and whether it is one the decoder was checked against |
| `planned_min_contract` | upstream's `plannedMinSupportedContract` |
| `error`, `failing_check` | the error, and the check that failed: `upstream`, `download`, `contract`, `decode`, `release_json`, `counts`, `diff`, `write`, `backcatalog` or `run` (the job stopped before it wrote a report) |
| `signals`, `warnings` | upstream signals that moved; warnings such as an unknown contract |
| `upstream_commit_range` | `<base>...<head>`: from the previous release's (or the stable release's) commit to the one decoded |
| `upstream_files_changed` | the files in that range that can bear on the decoder: `generate.lua`, `generator/`, `deprecations.lua`, `src/` (not corrections or translations), `docs/adr/`, `docs/storage-format.md`, `*.toc` |
| `run_url` | the run |

## Credit and attribution

Each release credits QuestieDB's authors as its TOC lists them, links the exact source tag, and states the licence. A consumer that shows the data to players should keep that credit with it.
