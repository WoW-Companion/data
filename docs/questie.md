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

The files:

| file | what |
|---|---|
| `LICENSE` | the GNU GPL version 3 text, as QuestieDB ships it (`gpl-3.0.md`) |
| `NOTICE` | the credit (QuestieDB's TOC `Author` line, verbatim), the exact upstream source (tag, commit, source link, download URL and its sha256), and what we changed |
| `QUESTIEDB-LICENSE.md` | QuestieDB's own `LICENSE.md` of that release |
| `manifest.json` | `license: "GPL-3.0"`, the upstream tag, commit, asset and storage contract, a sha256 for every table and every other file, and each table's source with its licence |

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

`internal/questiedb` reads `QuestieDB_Forever.toc` of the Forever zip that QuestieDB attaches to each GitHub release (`QuestieDB-<version>-Forever.zip`; the data is in the zip, not in a repository checkout). The TOC header names the storage contract; rows are `## X-<Type>-<id>-<field>[-<chunk>]: <base64 CBOR>` lines, long values are announced by a `~N~` line and sent in N chunks, and a row's scalars are in field `S`, stored as a map of the filled fields or as a positional list.

- Contracts 4 and 5 are read. A newer (or older) contract is refused by number: `QuestieDB format not recognised: unsupported storage contract 6 ...`.
- A flavor other than Forever, a TOC that is not baked, a missing meta file or field, a missing Forever `npcFlags` table, a missing area table, a missing GPL text, more than 10% of values that do not decode, or most quests without a name, each fail the build.
- Nothing is read from a player's machine: the only inputs are QuestieDB's public release files.

## When

The `questie` workflow runs daily (05:41 UTC), on manual dispatch (optionally for a given version) and on a push to `main` that touches the decoder or the workflow. One run at a time.

1. `wowc-data questie-check` asks QuestieDB's GitHub releases for the newest stable release (a plain `vX.Y.Z` tag that has a Forever zip: not a draft, not the rolling `preview` prerelease), and our releases whether `questie-forever-<version>` is published with all its assets. It stops when it is.
2. `wowc-data questie-build` downloads the zip by its public URL, decodes it, and runs the **count check**: `quests`, `npcs`, `objects` and `items` must each have rows, and each must be within 20% of the previous `questie-forever-*` release's count (read from that release's `manifest.json`). It then writes the release folder, `NOTICE` included, and verifies it against its own manifest.
3. `scripts/questie-publish.sh` packs it and runs `gh release create`, then checks every asset is attached. A release with the tag but missing assets (a publish that stopped halfway) is deleted and made again.

**A failure publishes nothing.** A decode failure (QuestieDB changed its format), a failed count check or a failed verification fails the run red before the publish step, and the previous release stays current. A QuestieDB format change is therefore caught here, in CI, and not on a player's machine.

`make questie-dryrun` runs the job on a machine, in the same order, without publishing; it needs the network and `zstd`.

## Credit and attribution

Each release credits QuestieDB's authors as its TOC lists them, links the exact source tag, and states the licence. A consumer that shows the data to players should keep that credit with it.
