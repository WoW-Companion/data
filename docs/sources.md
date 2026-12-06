# Data sources

## wago.tools (client tables)

Status: **client tables retrieved via wago.tools may be used, within the limits below (Operator ruling, 2026-11-20).**

Credit line: "Blizzard game client data, retrieved via wago.tools". The underlying game data is Blizzard's.

Ruling and limits:

- The Forever client's own tables, retrieved via wago.tools (which mirrors them and states no terms of its own), may be used, and facts derived from them published.
- Publish facts only: ids, numbers, levels, flags, slots, names and short labels.
- Never publish long-form text: quest descriptions, progress and completion text, item flavour text, book pages or gossip.
- Extracting the tables from the installed client is the long-term route, so the dataset does not depend on a site without published terms.

Route and pipeline: `/db2/{table}/csv?version={build}`, one request per table, one at a time with a pause between, cached under `dist/cache/{build}/` (git-ignored) with a `provenance.json` (source, product, build, retrieved time, the ruling as the license basis). Tables fetched: `ItemSparse`, `Item`, `QuestV2`, `QuestLineXQuest`, `QuestPOIBlob`, `Creature`, `CreatureDifficulty` (the last two feed `npcs`: name, classification, creature type, family, faction template and level range; no title or gossip text, no spawn coordinates).

Product confirmation (2026-11-20): product `wowf` is the WoW: Forever client.

- wago.tools' build list (`/api/builds`) shows `wowf` at version `1.60.1.71037` (created 2026-11-20 18:22:06), with earlier builds `1.60.1.70959` and `1.60.1.70938`. Its version series is 1.60.1.x.
- Corroboration: Blizzard's own forum post "Beta Client Update - September 22" (https://us.forums.blizzard.com/en/wow/t/beta-client-update-september-22/2358655) describes WoW Forever beta as version 1.60.1, build 69977, and the Warcraft wiki's `Patch 1.60.1` page (https://warcraft.wiki.gg/wiki/Patch_1.60.1) redirects to its "World of Warcraft: Forever" article. The wago.tools product code `wowf` itself is not named in either source; the match rests on the shared 1.60.1 version series, with wago.tools' build numbers (70938 to 71037) following the beta build 69977.
- Build used: `1.60.1.71037`.

Checked on 2026-11-20:

- `https://wago.tools/terms`, `/privacy` and `/about` return 404. The site publishes no terms page.
- `https://wago.tools/robots.txt` disallows `/db2` browsing and allows only `/db2/{table}/csv` exports and `/api/`.
- `https://wago.tools/llms.txt` describes `/db2/{table}/csv` as the permitted route for table downloads, with exact-version selection (`?version=`). It states no license, no redistribution terms and no attribution requirement.
- `https://wago.tools/apis` states no license or terms either.
- `https://wago.tools/api/builds/latest` lists product `wowf` at version `1.60.1.71037`.

The site states no terms; the ruling above is what permits use.

## Everloot (loot sources)

Status: **usable. Everloot's data is CC BY-SA 4.0, credited, with a paginated JSON API that needs no key.** Checked 2026-11-20.

- Licence: the repository README (https://github.com/Everloot/everloot) says "Published data: CC BY-SA 4.0, credited to Everloot contributors" (code is AGPL-3.0). `docs/DATA_POLICY.md` in that repository says: "Anyone may read it, copy it and build on it under CC BY-SA 4.0. What you build from it stays under the same licence." The site footer (https://everloot.app/docs) says "Everloot data CC BY-SA 4.0".
- Attribution wording (`docs/DATA_POLICY.md`): "Data from Everloot (https://everloot.app), CC BY-SA 4.0." Republishing without credit breaks the licence. Every answer also carries an `attribution` object and `X-Everloot-Licence`, `X-Everloot-Credit` and `Link` headers.
- Route: `GET https://everloot.app/api/rollups/drops?offset=&limit=` (OpenAPI 3.1 at https://everloot.app/api/openapi.json; API reference https://everloot.app/docs/api). "Corroborated drop rates with loot-window counts." Lists answer with `total` and `next` (the next page's full URL, `null` on the last); no key is needed to read. Without a key the API allows 30 requests per hour per address and 500 records per page; a free key (made at /docs/api/keys after signing in with Battle.net) raises that to 2,000 requests per hour and 5,000 records per page. A 429 carries `Retry-After`. `docs/DATA_POLICY.md` also names a `corpus.ndjson` open-data file but gives no URL; the pipeline does not use it.
- Rules (`docs/DATA_POLICY.md`): "No crawlers, no copying another database's rows, guides or text." The machine-readable endpoints are the intended route; the pipeline makes one request per page, 2 s apart, and stops on any error.
- Update cadence: the corpus snapshot "rebuilt every 10 minutes" (repository README); every answer's `dataAsOf` says when the uploads behind it were current, and the pipeline records it as the table's version.
- Data model: a rate row carries `sourceNpcId` or `sourceObjectId`, `itemId`, `kills` (loot windows opened, not kills), `drops`, `rate` (drops / kills), `rateLow` and `rateHigh` (95% Wilson range), `reporters` (distinct installs), `public`, and `tier` (`reported`, `verified` or `confirmed`).

Pipeline: `wowc-data fetch` follows `next` through every page and caches the union as `dist/cache/everloot/drops.json` (git-ignored) with the retrieval time, `dataAsOf` and attribution. `loot_sources` keeps rows with `public: true` that name a creature or object source; values are stored as Everloot gives them. The table's Parquet metadata and manifest source carry the credit line and `dataAsOf`.

Quest rewards: neither the client tables fetched here (no quest reward items; QuestV2 has three columns, and no QuestPackageItem or QuestObjective table exists for this build) nor the drops route carry them. `loot_sources` takes `quest reward` rows from Everloot's `GET /api/edges?rel=reward_from` (item to quest, `installs` as `reporters`, `evidence` as `tier`; rate fields zero). Checked 2026-11-21: that relation held 0 rows. Vendor sources: see "Everloot quests and vendor offers" below.

## Everloot quests and vendor offers (survey 2026-11-24)

Status: **usable under CC BY-SA 4.0, credited.** Re-surveyed 2026-11-24 with `DATA_POLICY.md` rules: no crawling, one request per page, 2 s apart, 500 records per page, about 20 requests in the hour (limit 30 without a key), no 429 seen. Attribution on every new table, in the manifest and in the release notes: "Data from Everloot (https://everloot.app), CC BY-SA 4.0."

Routes: `GET /api/corpus/public?kinds=quest` and `?kinds=vendor` (one record per upload, with a per-install pseudonym `installId`), `GET /api/coverage/settled?build=1.60.1.71037`, `GET /api/edges`, `GET /api/market/prices`. `dataAsOf` 2026-11-24T17:51Z on all.

| What | Count | Notes |
| --- | --- | --- |
| `quest` records | 3,273 | 1,799 distinct quest ids from 1,433 uploads; 508 ids are >= 90000 (Forever's own quests, up to 99260). Records carry `questId`, `title`, `level`, `rewardItemIds`, `category`, `faction`, `tag` (497) and `giverNpcId` (374 records, 296 quests). Not one record has `turnInNpcId` or `suggestedGroup`, and not one lists a reward item. Distinct installs per quest: 1 for 928 quests, 2 for 477, 3 for 251, 4 or more for 143. 313 quests carry conflicting values. |
| `/api/coverage/settled` quest list | 0 | no quest is settled yet for build 1.60.1.71037, so `settled` is false on every row. |
| `vendor` records | 1,793 | 480 vendors, 16,289 offers (`itemId`, `priceCopper`, optional `limitedStock`; 529 limited). 264 vendors seen by one install, 216 by two or more. Settled vendor list: 0. |
| `/api/edges?rel=sold_by` | 479 | item to npc, `installs` per edge. |
| `/api/edges?rel=reward_from` | 0 | still empty, as on 2026-11-21. |
| `npc_sighting` records | 47,617 | not imported here. |
| quest 94003 | absent | no record names it. |
| `/api/market/prices` | 1 realm | `CAMWOW US1 Realm 4 PvP`, Horde house only (2,000 items, 1,999 with a market value, newest day 2026-11-20, ageDays 4 on 1,940 rows, up to 17). Other realms are pending: `CAMWOW US1 Realm 1 PvE` and `CAMWOW US2 Realm 6 PvP` each have 1 of the 3 reporters needed. So a PvP realm is covered (Horde house), a PvE realm is not. Surveyed only: not imported and nothing depends on it. |

Import rule (`internal/everloot/corpus.go`): a quest is kept when it is in Everloot's settled list for the build, or when at least two distinct installs reported its title. Each field takes the value most installs reported (the smallest on a tie) and is null unless the quest is settled or at least two installs reported that value. `reporters` is the installs that reported the quest at all. Facts only: titles, category and tag as published, no description text. Reward items become `loot_sources` `quest reward` rows (`source_id` the quest id) when the quest is settled or two installs listed the item; none exist yet. Vendor offers are kept when the vendor is settled or two distinct installs listed the item; the price is the one most installs saw; `limited` is true when any install saw limited stock. Each offer is also a `loot_sources` `sold by` row (`source_id` the vendor npc, rates zero, `tier` settled or corroborated). The settled lists are read as delta-encoded ids, as `/api/coverage/settled` describes ("sorted and delta-encoded"); both are empty today, so the decoding is unproven against live data.

Pipeline: `wowc-data fetch` caches the records as `dist/cache/everloot/corpus.json` (git-ignored); `build` reads it, and a missing file gives empty tables. Quest chains stay out: Everloot has no pre-quest or follow-up fields.

## Everloot quest lines (survey 2026-11-24)

Status: **no public rows; nothing imported.** Everloot's upload protocol defines a `quest_chain_catalog` record (`questLineId`, `name`, `questIds` in order, `truncated`; OpenAPI 3.1 at https://everloot.app/api/openapi.json), but the public corpus does not serve it. Surveyed 2026-11-24 with 3 requests (2 s apart, no 429): `GET /api/corpus/public?kinds=quest_chain_catalog` answers 400 `Unknown record kind.`, and the OpenAPI `kinds` filter enum lists only `npc_sighting, loot, quest, vendor, item_seen, guild_snapshot, raid_lockout, attendance, loot_award, gear_snapshot, collection_catalog, collection_owned, auction_scan, recipe_seen, price_seen, recipe_observed, trainer_seen, gold_snapshot, money_event, map_bounds, instance_entrance, encounter, object_sighting, item_fact`. No other route (`/api/edges`, `/api/items`, `/api/history`, rollups) carries quest lines. The unfiltered corpus holds 125,475 records from 1,433 uploads, too many to page through in the 30 requests an hour, and the quest-line kind is not a documented read.

| What | Count |
| --- | --- |
| `quest_chain_catalog` records / distinct quest lines | 0 / 0 public |
| lines with quest ids >= 90000 | 0 |
| `truncated` lines | 0 |
| agreement across installs | not measurable |
| quest 94003 in any line | no |

No `quest_lines_observed` table was added. Revisit if Everloot adds the kind to its public corpus; the intended rule then: keep a line when at least 2 distinct installs report the same ordered id list, else the longest prefix-consistent superset that at least 2 agree with.

## Talent trees (client tables)

Checked 2026-11-21 against build `1.60.1.71037`, same route and ruling as above. This client generation uses the trait-tree family (a classic-style `Talent`/`TalentTab` pair also exists and is not used).

Tables fetched: `TraitNode`, `TraitNodeGroup`, `TraitNodeGroupXTraitNode`, `TraitNodeXTraitNodeEntry`, `TraitNodeEntry`, `TraitDefinition`, `TraitEdge`, `TraitCond`, `SkillLineXTraitTree`, `SkillRaceClassInfo`, `ChrClasses`, `SpellName`.

- `talent_trees`: one row per `TraitNodeGroup` (tree, group, order by group id). `required_points` is `TraitCond.SpentAmountRequired` for the group. The class comes from `SkillLineXTraitTree` (tree to skill line), `SkillRaceClassInfo` (skill line to class mask) and `ChrClasses`; 9 trees resolve to a class, the others (34 groups) have none.
- `talent_nodes`: one row per `TraitNode`. A node sits in many groups, so `group_ids` is a list. Spell, name and max rank come from the node's first entry by `_Index` (`TraitNodeXTraitNodeEntry`, `TraitNodeEntry`, `TraitDefinition`); the name is the definition's override name or, if empty, the spell's name from `SpellName`. `prerequisite_node_ids` are the `LeftTraitNodeID`s of `TraitEdge` rows pointing at the node, whatever the edge type.
- Names the tables do not carry: no table holds a tree or group name (`TraitTree.TitleText_lang` and `TraitNodeGroup` have no name), so `group_name` is null. The class's specialisation names exist only as skill lines (priest: "Holy", "Shadow Magic", "Discipline") with no key tying them to a group.

## Curated talent builds

`curated/talents/` is hand-written for this project (no guide-site text) and published as `talent_builds`, with the source "curated (unverified)": these are the project's old invented bands, not authoritative, and are being replaced by the Icy Veins WoW Forever leveling builds (https://www.icy-veins.com/wow-forever/), the reference the Operator chose for talent advice. A spec's rows read from its guide carry the source "icy-veins.com WoW Forever leveling guides", exact levels, one point per row, and the page URL and fetch time; its key leveling talents, ranked, are published as `talent_priorities` (from `curated/talent_priorities.json`, reasons in our own words, no guide prose). **Status: icy-veins.com answered every request from this build machine with a Cloudflare 403 challenge, so no guide has been read yet: all 27 specs are still "curated (unverified)" and `talent_priorities` is empty.** Node ids, names and max ranks are checked against the talent tables above at every `make dataset`. See `curated/README.md`.

## Quest level, minimum level and zone (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools) and Everloot's API. Row counts are data rows.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `QuestV2` | 6,626 | `ID`, `UniqueBitFlag`, `UiQuestDetailsThemeID` only: no level, minimum level or zone |
| `QuestPOIBlob` | 57 | `QuestID` to `MapID` and `UiMapID` (22 quests with a non-zero `UiMapID`) |
| `UiMap` | 60 | `ID` to `Name_lang` (zone, continent and city names) |
| `QuestLine`, `QuestLineXQuest` | 3 and 22 | quest line membership; no level or zone |
| `QuestSort` | 39 | sort names ("Epic", old dungeon labels), no key from `QuestV2` |
| `QuestInfo` | 7 | quest type names, no key from `QuestV2` |
| `QuestXP` | 100 | XP by level and difficulty; keyed by level, not by quest |
| `ContentTuning` | 102 | level squish, scaling and `XpMultQuest` by tuning id; nothing in the quest tables points at a tuning id |
| `AreaTable` | 1,404 | area names; nothing ties a quest to an area |
| `QuestPOIPoint` | 121 | coordinates for POI blobs; no level or zone |
| `QuestV2CliTask`, `QuestObjective`, `Quest` | – | "Table not found" |
| Everloot `/api/edges?rel=located_in` | 540 | npc to zone only; no quest rows. `reward_from` holds 0 rows; the client layer (`/api/edges/client-layer`) has no quest relations. |

Outcome, per `quests` column:

- `level`, `min_level`: **no allowed source holds them**, so both are always null. Nothing is inferred (not from `QuestXP`, `ContentTuning` or the quest's zone).
- `zone_id`: the `UiMapID` of the quest's first `QuestPOIBlob` row (lowest `ID`), when non-zero. Source: wago.tools `QuestPOIBlob`.
- `zone_name`: `UiMap.Name_lang` for that `zone_id`; null when `UiMap` has no named row. Source: wago.tools `UiMap`. It is a short map label.

`UiMap` is fetched with the other client tables and its `ID` and `Name_lang` columns are required (a missing column is an error, as for every table).

Live coverage (2026-11-21 run): see the mission report; zone is non-null for 22 of 6,626 quests (0.33%), level and min_level for none.

## Item stat values, armor, damage and speed (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools). Row counts are data rows.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `ItemSparse` | 19,400 | `StatModifier_bonusStat_0..9` (stat type ids, -1 for an empty slot), `StatPercentEditor_0..9` (a share of a level budget in 1/10000, e.g. 10000, 8000; not an amount), `ItemDelay` (weapon speed in ms; non-zero on 1,926 rows), `ItemLevel`, `DmgVariance`. No stat amount, armor or damage column. |
| `Item` | 32,009 | `ClassID`, `SubclassID`, `InventoryType`; no stats |
| `RandPropPoints` | 300 | per-item-level budget tables (`Epic_*`, `Superior_*`, `Good_*`) |
| `ItemArmorTotal` | 100 | armor by item level for cloth, leather, mail, plate |
| `ItemArmorQuality`, `ItemArmorShield` | 100, 100 | armor quality multipliers; shield armor by item level |
| `ItemDamageOneHand`, `ItemDamageTwoHand` (and `...Caster`), `ItemDamageAmmo` | 100 (ammo 1,000) | damage per second by item level and quality |
| `ItemStatEffect`, `ItemSparseStat`, `ItemStat`, `ItemScalingTable` | – | "Table not found" |

Finding: this build stores no per-item stat amount, armor value or damage range. The amounts are computed by the client from the budget tables above, the item's level, quality and slot, and `StatPercentEditor`. Reproducing that is a derivation, not a read of client data, and the rule is that no value is inferred. So the budget tables are not fetched and:

- `items.stats`: one `{type, value}` per listed stat, in slot order. `type` is `StatModifier_bonusStat_n` (ItemSparse). `value` is always null.
- `items.armor`, `dmg_min`, `dmg_max`: always null.
- `items.speed_ms`: `ItemSparse.ItemDelay` for weapon-class items (`Item.ClassID` 2) with a non-zero delay; null otherwise. This is a direct client value.
- `items.stat_types` (existing, ids only) is kept unchanged.
- `stat_types` table (id, label): the client's item stat enum (ITEM_MOD_*) ids 0 to 56 with short labels, written as constants in `internal/tables/itemstats.go`; it is not fetched from a table (the build has no table for it). The enum is from the public documentation of that enum, not verified against this client. Stat ids above 56 appear on items (83 to 136, 1 to 87 items each) and have no label.

`ItemSparse` columns `StatPercentEditor_0` and `ItemDelay` are required (a missing column is an error, as for every table).

Live coverage (2026-11-21 run, required level 1 to 30): among armor (`ClassID` 4) and weapon (`ClassID` 2) items, 711 of 2,588 (27.5%) list at least one stat type (armor 591 of 1,663, 35.5%; weapons 120 of 925, 13.0%). With a stat amount (`stats.value`): 0 of 2,588. With armor, `dmg_min` or `dmg_max`: 0. With `speed_ms`: 908 of 925 weapons.

## Profession recipes, reagents and skill-up ranges (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools). Row counts are data rows.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `SkillLine` | 154 | `ID`, `DisplayName_lang`, `CategoryID` (11 = primary profession, 9 = secondary profession and also riding and racial lines), `ParentSkillLineID`. Two "Test Profession [DNT]" lines (2933, 2934) are excluded. |
| `SkillLineAbility` | 7,853 | `SkillLine` to `Spell`, with `MinSkillLineRank`, `TrivialSkillLineRankLow`, `TrivialSkillLineRankHigh`, `AcquireMethod`, `NumSkillUps` |
| `SpellReagents` | 3,319 | one row per spell: `Reagent_0..7` (item ids), `ReagentCount_0..7` |
| `SpellEffect` | 43,538 | `SpellID`, `EffectIndex`, `Effect` (24 CreateItem on 3,351 rows, 157 CreateRandomItem on 18), `EffectItemType` (the item made) |
| `SpellName` | 32,503 | spell names (already fetched for talents) |

Tables fetched for this: `SkillLine`, `SkillLineAbility`, `SpellReagents`, `SpellEffect`. Their columns used are required (a missing column is an error, as for every table).

- `recipes`: one row per `SkillLineAbility` row whose `SkillLine` is a profession line (`CategoryID` 11 or 9, no `[DNT]` line) and whose spell has at least one reagent or a CreateItem/CreateRandomItem effect, once per (skill line, spell). That filter leaves out racial and riding abilities, gathering abilities with no reagent or item (Find Minerals and the like), and recipes with neither. Columns: `spell_id` (`Spell`), `skill_line_id`, `skill_line_name` (`SkillLine.DisplayName_lang`), `name` (`SpellName.Name_lang`, null when empty), `creates_item_id` (`SpellEffect.EffectItemType` of the lowest `EffectIndex` item-making effect; null when none, e.g. enchants), `learn_skill` (see "Learn skill" below; the client's `MinSkillLineRank` is only one source), `learn_skill_source`, `yellow_skill` (`TrivialSkillLineRankLow`), `grey_skill` (`TrivialSkillLineRankHigh`). A 0 in a rank column means none and is stored as null.
- Which rank is which colour follows the commonly documented reading of these columns (low = yellow, high = grey); the client's own files do not label them. The client stores no green threshold, so `recipes` has no green column; nothing is derived from the other two.
- `recipe_reagents`: one row per reagent of each `recipes` spell, from `SpellReagents` slots 0 to 7 where the item id and the count are both positive; a reagent listed in two slots is summed. `ReagentReCraftCount_n` and `ReagentSource_n` are not read.
- No description text is read.

Live coverage (2026-11-21 run): 2,522 recipes and 8,475 reagent rows. Recipes per skill line: Blacksmithing 506, Leatherworking 592, Tailoring 471, Engineering 275, Enchanting 262, Alchemy 196, Cooking 133, First Aid 32, Poisons 26, Mining 18, Herbalism 3, Fishing 3, Skinning 3, Survival 1, Comprehension 1. All have reagents; 2,337 create an item (Enchanting: 82 of 262); 2,520 carry both yellow and grey ranks.

## Dungeons, raids and their bosses (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools). Row counts are data rows.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `Map` | 78 | `ID`, `MapName_lang`, `InstanceType` (0 open world, 1 dungeon, 2 raid, 3 battleground), `CorpseMapID` (the map of the entrance, -1 when none), `Corpse_0` and `Corpse_1` (entrance position, 0 when none), `MaxPlayers`, `AreaTableID` (0 on most instance maps) |
| `DungeonEncounter` | 376 | `ID`, `Name_lang`, `MapID`, `DifficultyID` (0 on nearly all), `OrderIndex`; no creature id |
| `MapDifficulty` | 142 | `MapID` to `ContentTuningID` |
| `ContentTuning` | 102 | `LfgMinLevel`, `LfgMaxLevel` (non-zero on 2 rows; the other level columns are squish and scaling values, not a level range) |
| `LFGDungeons` | 76 | names and `ContentTuningID`; `MapID` is 0 on every row, so it cannot be tied to a map except by name |
| `AreaTable` | 1,404 | area names; no key from an instance map to its entrance zone |
| `JournalInstance`, `JournalEncounter`, `JournalEncounterCreature`, `JournalEncounterItem` | – | "Table not found": no encounter-to-creature or encounter-to-loot link in the client tables |
| Everloot `/api/edges` | – | `located_in` is npc to zone; nothing ties an npc to an instance or encounter |

Tables fetched for this: `Map`, `DungeonEncounter`, `MapDifficulty`, `ContentTuning`. Their columns used are required (a missing column is an error, as for every table). `Creature` (already fetched) is read for the boss link.

- `instances`: one row per `Map` with `InstanceType` 1 or 2, leaving out placeholder maps (empty name, a name starting with `<`, or containing "Test"). Columns: `map_id`, `name` (`MapName_lang`), `instance_type` (`dungeon` or `raid`, as the client types it; the client also types a few city and scenario maps as dungeons), `max_players` (`MaxPlayers`, null when 0), `entrance_map_id` (`CorpseMapID`, null when -1), `entrance_x` and `entrance_y` (`Corpse_0`, `Corpse_1`, null when both 0), `min_level` and `max_level` (`ContentTuning.LfgMinLevel` and `LfgMaxLevel` of the map's lowest-id `MapDifficulty` row that has a non-zero pair; null otherwise).
- Zone of the entrance (see "Dungeon gaps" below for the curated and observed zone columns): no client table names it (`AreaTable` holds no map-to-entrance key, and the entrance position is a world coordinate), so there is no zone column; `entrance_map_id` and position are what the client gives. Surveyed 2026-12-04 against build `1.60.1.71037` and the newer `wowf` builds `1.60.1.71091` and `1.60.1.71139`: the client carries **no** `AreaTriggerTeleport`, `JournalInstance` or `JournalInstanceEntrance` (wago.tools answers "Table not found"); `AreaTrigger` (333 rows: position, `ContinentID`, radius) names no target map, and the triggers on an instance's own map are its inside. So the entrance of an instance is the `Map` row's `CorpseMapID` and `Corpse_0/1` position, placed on the zone map by `map_bounds` (`entrance_zone_*`, source client). `Map` 2970 (The Drowned City) has none (`CorpseMapID` -1), nor any `AreaTrigger`, so its entrance is curated. Levels: `LFGDungeons` (77 rows, `MapID` 0 on every row, so matched to a map by exact name) points at a `ContentTuning` row; that row's `LfgMinLevel` and `LfgMaxLevel` are zero for every dungeon here, so the table gains no level today. The `MinLevelSquish` and `MaxLevelSquish` values (a single number such as 16 for the Deadmines, 35 for The Drowned City) are not read: they are one level, not a range, and match no recommended range.
- `instance_bosses`: one row per `DungeonEncounter` whose `MapID` is an `instances` map. Columns: `map_id`, `encounter_id` (`ID`), `name`, `order_index`, `difficulty_id`, and `creature_id`. The client has no encounter-to-creature key, so `creature_id` is the one derived column: the `npcs.id` (client or Everloot-named row) when exactly one npc carries the encounter's exact name, null otherwise. Join `creature_id` to `loot_sources` (`source_kind` creature) for drops.
- No description text is read.

Live coverage (2026-11-21 run): 52 instances (39 dungeon, 13 raid) and 372 boss rows on 44 of them. Entrance map on 27 instances (position on 25), max players on 31, min and max level on 1. `creature_id` on 0 of 372 bosses: the fetched `Creature` table holds only 189 rows and none matches an encounter name, so no boss links to `loot_sources` (52 creature sources there).

## Dungeon gaps: level ranges, entrance zones, boss links, instance quests (survey 2026-11-24)

Status: **partly closed.** Levels and entrance zones are filled from a curated file; boss loot and boss links stay empty because no allowed source ties an encounter to a creature. Credit on everything from Everloot: "Data from Everloot (https://everloot.app), CC BY-SA 4.0."

Everloot survey (`GET /api/corpus/public?kinds=...`, 2 s apart, 500 per page, stopped on the first 429): `encounter` 723 records in 2 pages, 115 distinct (instance, encounter) pairs on 19 instances; `instance_entrance` 37 records on 28 (instance, zone) pairs for 16 instances; `loot` 24,996 records (50 pages) and `npc_sighting` 47,722 (96 pages), neither paged: the 30-an-hour limit without a key cannot carry them, and a first full fetch hit a 429 (`Retry-After` 2,973 s), so the corpus fetch was re-run after the wait.

| Everloot kind | Fields read | Used for |
| ------------- | ----------- | -------- |
| `encounter` | `installId`, `encounterId` (the client's `DungeonEncounter.ID`), `instanceMapId`, `success` | `instance_bosses.reporters`: installs that killed it, kept at 2 or more. All 115 pairs match a client encounter id; the names are in each install's own language (French, Spanish) and are never kept. The record carries no creature id and no level. |
| `instance_entrance` | `instanceMapId`, `mapId` (a UiMap id), position | `instances.entrance_zone_*`: kept only when at least 2 installs name the zone and no install names another. Installs queueing from a city report the city, so most instances disagree with themselves (Deadmines is reported in Durotar and Arathi Highlands) or have one install, and only The Drowned City (Durotar, 2 installs) passes. |
| `loot` | `sourceNpcId`, items; no map and no creature name | Not read: nothing in a loot record ties it to an instance. |

Curated file: `curated/instances.yaml` holds the typical level range and entrance zone (UiMap id and name) of 26 classic dungeons and raids, status "advisor default, not authoritative; typical ranges", a source per row. The build checks each row against `instances` and `UiMap` and fails on a mismatch. Precedence: the client's content tuning range first (only Ruins of Lordaeron, 27 to 27), then the curated range; an observed entrance zone first, then the curated one. No Everloot record carries an instance level, so `level_source` is `client` or `curated`; `observed` is reserved. The other 25 maps (cities, scenarios, season-specific maps) have no settled range and stay null.

Boss links: `LinkBosses` still keys on the exact name, and now also picks, among several npcs of one name, the one that is a loot source. With 101 creature loot sources and 35 named npcs, 0 of 372 bosses link, so no `loot_sources` row carries `map_id` (the column and the tagging are in place for when a link exists). Linking needs a creature-to-name source: the `npc_sighting` kind (npc id, name, rank) would give it but is 96 pages; revisit with an API key.

Instance quests (`instance_quests`: `map_id`, `quest_id`, `reason`): `category` where an observed quest's log heading equals an instance name (case and a leading "the" ignored; a name shared by two instances counts only when one has a level range), and `zone` where the client quest's zone names an instance (0 rows: client quest zones are open-world UiMaps). 75 rows on 14 instances. The third source in the plan, quests whose objective creature drops only inside an instance, is not derivable: no allowed source holds quest objectives.

Coverage before and after (build 1.60.1.71037):

| | Before | After |
| - | -----: | ----: |
| instances with a level range | 1 of 52 | 27 of 52 |
| instances with an entrance zone | 0 | 27 |
| bosses linked to a creature | 0 of 372 | 0 of 372 |
| bosses corroborated by Everloot kills | – | 84 (14 instances) |
| boss loot rows (`loot_sources.map_id`) | 0 | 0 |
| instance quests | – | 75 |

## Crafted sources in `loot_sources`

`loot_sources` also holds `source_kind` `crafted` rows, derived only from the client `recipes` table (no Everloot data, no network beyond the recipe fetch). One row per recipe whose `creates_item_id` is set (a spell listed under two skill lines gives one row, the lower skill line id):

- `item_id`: the recipe's `creates_item_id`; `source_id`: the recipe spell id (`recipes.spell_id`).
- `profession`: the recipe's skill line name (`skill_line_name`); `learn_skill`: the recipe's resolved `learn_skill` (see "Learn skill"), null when it has none.
- `kills`, `drops`, `rate` and `reporters` are 0 and `rate_low`, `rate_high`, `tier` and `everloot_data_as_of` are null: there is no drop chance.

`profession` and `learn_skill` are new nullable columns, null on every creature, object and quest reward row; those rows are otherwise unchanged. The table's Parquet metadata and manifest sources list the Everloot credit and the client source. `item_id` is not checked against `items`: a created item the fetched item tables lack still gets a row (329 live).

Live coverage (2026-11-21 run, build 1.60.1.71037): 2,336 crafted rows of 2,667 in `loot_sources`. By profession: Leatherworking 592, Blacksmithing 506, Tailoring 470, Engineering 272, Alchemy 196, Cooking 132, Enchanting 82, First Aid 32, Poisons 26, Mining 18, Fishing 3, Herbalism 3, Skinning 3, Comprehension 1. Existing rows: 294 creature, 37 object, 0 quest reward.

## Creature zones (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools) and Everloot's API.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| Everloot `/api/edges?rel=located_in` | 542 | creature (`npc`) to zone, 531 distinct creatures, 33 distinct zones, `evidence` `observed` on every row, `installs` per edge. The zone id is a client `UiMap` id (all 33 are named in `UiMap`: 1413 The Barrens, 1434 Stranglethorn Vale, 1458 Undercity). |
| wago.tools `CreatureSpawn`, `CreatureXMap`, `SpawnGroup`, `CreatureXContribution` | – | "Table not found": the client tables carry no creature spawn or placement data |
| `Creature`, `CreatureDifficulty` | 189, – | no map, area or zone column |
| `UiMap` | 60 | `ID` to `Name_lang` (already fetched for quests) |
| `instance_bosses.creature_id` (DATA-014) | 0 of 372 | the only instance link for a creature is null on every boss, so no creature gets a zone from its instance |

Outcome, per `npcs` column:

- `zone_id`: the `UiMap` id of the creature's `located_in` edge. A creature with several edges takes the one with the most `installs`, the lowest zone id on a tie. Source: Everloot (CC BY-SA 4.0, credited as for `loot_sources`).
- `zone_name`: `UiMap.Name_lang` for that id; null when `UiMap` has no named row.
- `zone_source`: `everloot located_in` on every row that has a zone; null otherwise. Nothing is inferred (not from the creature's level, faction or name, nor from the drop table).
- No client table or instance link supplies a zone, so Everloot is the only source. The edges are fetched with the drop rates and cached in `dist/cache/everloot/drops.json`; a cache written before this column existed holds no edges and has to be deleted to refetch.

`loot_sources` has no zone column: a creature source's zone is its creature's, so join `loot_sources.source_id` to `npcs.id` where `source_kind` is `creature`, and read `zone_id`, `zone_name` and `zone_source`. A denormalized column would hold the same values and would not reach more rows.

Live coverage (2026-11-21 run): `npcs` has 189 rows and 0 have a zone. Everloot places 531 creatures but none of them is among the 189 client creature rows, and none is among the 52 creatures that `loot_sources` names (294 creature rows). So 0 of 294 creature sources (0.0%) have a zone, by the join or by id. The two Everloot sets (creatures with a drop and creatures with a location) do not overlap, and the client `Creature` table fetched for this build is a small slice of the creatures that exist.

## Item sell and buy prices, item sets and quest lines (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools). Row counts are data rows.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `ItemSparse` | 19,400 | `SellPrice` and `BuyPrice` in copper (non-zero on 12,040 and 12,679 rows); also `PriceVariance`, `PriceRandomValue`, not used |
| `ItemSet` | 545 | `ID`, `Name_lang`, `ItemID_0..16` (0 for an empty slot); 541 sets list at least one item |
| `ItemSetSpell` | 1,505 | set bonus spells by threshold; not used (spell text, no item facts) |
| `QuestLine` | 3 | `ID`, `Name_lang` (`Description_lang` is long-form text and is not read) |
| `QuestLineXQuest` | 22 | `QuestLineID`, `QuestID`, `OrderIndex` (the position in the line) |

Outcome:

- `items.sell_price`, `items.buy_price`: copper from `ItemSparse`; null when the client stores zero (no price). A zero is not read as "sells for nothing".
- `item_sets` (`set_id`, `name`, `item_id`): one row per set and member item from `ItemSet.ItemID_0..16`, empty slots dropped, an item repeated in a set kept once. 3,141 rows over 541 sets. Only 895 of the 3,141 member ids are in `items`: `ItemSet` lists ids for pieces this client's `ItemSparse` does not carry.
- `quest_lines` (`line_id`, `name`, `position`, `quest_id`): 22 rows over 3 lines, ordered by `OrderIndex` from 0. This is every quest line this build has. `quests.quest_line_id` (the first line of a quest) is unchanged.

The tables `ItemSet` and `QuestLine` are fetched with the others, and the columns above are required (a missing column is an error, as for every table).

Live coverage (2026-11-21 run): `sell_price` non-null on 12,040 of 19,400 items (62.1%), `buy_price` on 12,679 (65.4%).

## Gathering nodes (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` (wago.tools) and Everloot's API. Row counts are data rows.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `GameObjects` | 1,526 | `ID`, `Name_lang`, `TypeID`, `OwnerID` (map), position, `PropValue_0..7`. `TypeID` is 5 (decor) on 1,521 rows, 48 on 3, 38 on 2: **no chest-type (3) object**, so no node row carries a lock id. None of the Everloot object ids is in it. |
| `Lock` | 315 | per slot `Type_n` (2 = skill), `_Index_n` (the `LockType`), `Skill_n` (rank). 34 locks have a Herbalism slot and 19 a Mining slot. |
| `LockType` | 23 | `ID`, `Name_lang`: 2 Herbalism, 3 Mining, 19 Fishing. |
| Everloot `/api/rollups/drops` | 50 public object rows, 9 objects | object ids with items (e.g. 1731 drops Copper Ore, 1735 Iron Ore and 20920 Blueleaf Tuber); no name, profession, skill or zone. |
| Everloot `/api/edges`, `/api/edges/client-layer` | – | no object edge except `dropped_by` (item to object); the client layer has only item and spell relations. |

Outcome: the client tables say which locks need Herbalism or Mining and at what rank, but nothing links an object to a lock, and Everloot adds no profession or skill. A node's profession is not read from its loot (Copper Ore, Blueleaf Tuber), its name or its id: that would be an inference.

- Pipeline: `GameObjects`, `Lock` and `LockType` are fetched (columns required). A node is a `GameObjects` row of `TypeID` 3 whose `PropValue_0` is a `Lock` with a skill slot (`Type_n` 2) whose `LockType.Name_lang` is Herbalism or Mining; the first such slot's `Skill_n` is `skill_required`.
- An Everloot object row whose `source_id` is such a node becomes `source_kind` `gathered` (same counts and rates), with `node_id` (the object id), `node_name` (`GameObjects.Name_lang`, null when empty), `profession` and `skill_required`. Object rows for any other object stay `object`.
- Zone: no allowed table places a game object in a zone (`OwnerID` is a map; the position is a world coordinate and no table maps it to a `UiMap`), and Everloot has no `located_in` edge for an object. So gathered rows carry no zone column.

Live coverage (2026-11-21 run): 0 gathering nodes found, 0 `gathered` rows; the 50 object rows in `loot_sources` stay `object`. The mapping code is tested on fixtures and will apply if a later build's `GameObjects` carries chests.

## Creature names and boss links (survey)

Surveyed 2026-11-21 against build `1.60.1.71037` and Everloot's API.

Root cause of the `npcs` / `loot_sources` mismatch: the id space is right and the client table is small. `Creature` and `CreatureDifficulty` for this build (product `wowf`) hold 189 rows each in wago.tools' export, and `Creature.ID` is the creature id Everloot uses (`sourceNpcId`); no filter and no difficulty-id join drops rows. None of the 189 ids is a creature that `loot_sources` names, so nothing resolved. A second gap: `loot_sources` keeps `public: true` rows only (57 creature ids), while the 531 creatures Everloot places in a zone (`located_in`) are the ids of its non-public rows, so no located creature is a public loot source either.

Outcome:

- Name: Everloot's drop rows carry `sourceName` (with `sourceNameTier`) on creature rows. `npcs` gets a row, with id and name only, for each `loot_sources` creature id the client lacks and a public row names; `name_source` is `everloot sourceName` there and null on client rows. The best corroborated name wins, the smallest string on a tie. A creature no public row names (42 of 57) stays out of `npcs`: the name column is never empty and a name is never inferred. Everloot's per-entity tooltip route is not used (one entity per request, not a bulk feed).
- Level, classification, type, family, faction: client facts, and the client has no row for these ids, so `classification`, `creature_type` and `family_id` are now nullable (null on Everloot-only rows) and the level range stays null. Zone: `located_in` covers none of the 15 (see above).
- `instance_bosses.creature_id`: linked by exact unique name against `npcs` after the Everloot rows are added. No client table or Everloot relation links an encounter to a creature (`JournalEncounterCreature` does not exist for this build). None of the 15 Everloot names equals an encounter name, so 0 of 372 bosses link; no allowed source supports a link.
- Instance level ranges: tried again. `LFGDungeons` (76 rows, `MapID` 0 on the rows checked, joinable to a map by name only) points at `ContentTuning`, and only 2 of its 102 rows hold `LfgMinLevel`/`LfgMaxLevel`; 1 of 52 instances has a range, as before. No allowed source holds the rest.
- `make dataset` prints the share of distinct `loot_sources` creature ids resolved in `npcs` (and with client rows alone) and the share of bosses linked.

Live coverage (2026-11-21 run): creature ids in `loot_sources` resolved in `npcs`: before 0 of 57 (0.0%), after 15 of 57 (26.3%); with a zone 0; bosses linked 0 of 372; `npcs` 189 client rows plus 15 from Everloot.

## Class spells by level (survey)

Surveyed 2026-11-22 against build `1.60.1.71037` (wago.tools; client tables, facts only, no description text read). Source credit: "Blizzard game client data, retrieved via wago.tools", as for every table.

| Source | Rows | Holds |
| ------ | ---: | ----- |
| `SkillLine` | 154 | `CategoryID` 7 = class lines (Arms, Fury, Holy ... but also Pet, Mounts, Companions, Runes, Engraving) |
| `SkillRaceClassInfo` | 186 | `SkillID`, `ClassMask`: which classes a line belongs to. Class lines have one class; Mounts, Companions, Runes and Engraving carry every class |
| `SkillLineAbility` | 7,853 | `SkillLine`, `Spell`, `ClassMask` (0 = the line's), `SupercedesSpell` (the previous rank), `AcquireMethod` |
| `SpellLevels` | 13,082 | `SpellID`, `DifficultyID`, `SpellLevel` (the level it is learnable at), `BaseLevel`, `MaxLevel` |
| `Spell` | 37,687 | `NameSubtext_lang` ("Rank 2"); the description columns are not read |
| `SpellName`, `ChrClasses` | | spell names; class ids (class id n is bit n-1 of a class mask) |

`class_spells`: one row per (class, skill line, spell) from `SkillLineAbility` rows on a `CategoryID` 7 line whose `SkillRaceClassInfo` masks name exactly one class (this drops Mounts, Companions, Runes, Engraving) and whose name does not start with Pet, Beast Training or Explorer; the ability's own `ClassMask`, when set, narrows the class. Level is `SpellLevels.SpellLevel` of the difficulty-0 row, `BaseLevel` when that is zero (the lowest across rows); an ability with neither, or with no name, is left out. Talents are trait nodes, not skill line abilities, and professions and racials sit on other categories, so none are included.

- `trained` is always null. `SkillLineAbility.AcquireMethod` takes 0, 2 and 3 on class lines but nothing in the client tables or in its documentation says which means "a trainer teaches it", so nothing is derived.
- First ranks learned at level 1 (for example Heroic Strike rank 1) have no `SpellLevels` row, so they are not listed; `superseded_spell_id` of rank 2 can still name them.
- Not added to `names`: the index holds one row per named entity, and class spells repeat a name per rank.

## Profession data: how recipes are learned, trainers, gathering, fishing, disenchanting (survey 2026-11-24)

Surveyed against build `1.60.1.71037` (wago.tools; Everloot's public API). Credit on everything from Everloot: "Data from Everloot (https://everloot.app), CC BY-SA 4.0."

**Recipe items** (`recipe_items`: `item_id`, `teaches_spell_id`, `profession`, `required_skill`). Client tables: `ItemXItemEffect` (`ItemID`, `ItemEffectID`) and `ItemEffect` (`ID`, `SpellID`, `TriggerType`), `SpellEffect` (`Effect` 36 LearnSpell, `EffectTriggerSpell`) and `ItemSparse.RequiredSkillRank`. `ItemEffect` carries no item id in this client: the join table does. Two forms link an item to a `recipes` spell: a use effect (`TriggerType` 0) whose spell has a LearnSpell effect pointing at the recipe (what the plan assumed), and a learn-spell effect (`TriggerType` 6) whose `SpellID` is the recipe. The first form alone finds 8 items: the client's LearnSpell effects leave `EffectTriggerSpell` at 0 for recipe items (for example "Recipe: Westfall Stew" has effect 97069 on spell 402265, effect 36, trigger spell 0, and effect 222181 of type 6 on spell 2543, the recipe). The second form carries the rest. `profession` is the recipe's skill line name, `required_skill` is `RequiredSkillRank` (null when 0). Where an item comes from is `loot_sources` (vendor, drop, quest reward), joined on `item_id`.

#### Learn skill

`recipes.learn_skill` is the skill rank needed to learn a recipe, and `recipes.learn_skill_source` says where it came from. The client's `SkillLineAbility.MinSkillLineRank` is 1 for nearly every trainer recipe (the real gate is on the trainer), so it is the last real source, not the first. In order:

1. `trainer`: the recipe's `trainer_spells.required_skill` (offers two installs agree on; the lowest across trainers).
2. `recipe_item`: the teaching item's `recipe_items.required_skill` (`ItemSparse.RequiredSkillRank`; the lowest across items).
3. `client`: `MinSkillLineRank`, when greater than 1.
4. `estimate`: `yellow_skill - k * (grey_skill - yellow_skill)`, rounded, raised to a tier floor, then clamped to between 1 and `yellow_skill` (the clamp to yellow wins). `k` is chosen from 0, 0.5, 1, 1.5 and 2 by the lowest mean absolute error against every recipe with a source other than `estimate` and a `yellow_skill`; the build log prints each candidate's error. The tier floor is the skill the tier's trainer asks for: 50 when `yellow_skill` is above 75, 125 above 150, 200 above 225 (tier caps 75, 150, 225, 300 are used only to place this floor, never as a learn skill). A recipe with no source and no `yellow_skill` has null `learn_skill` and `learn_skill_source`. A recipe that a guide route (`profession_routes`) makes from skill N on cannot need more than N, so an estimate above N is lowered to the lowest such N and keeps the source `estimate` (`ApplyRouteLearnBounds`, `internal/tables/routelearn.go`; the build log lists each one). A trainer's, an item's or the client's figure is never changed this way: where a guide step starts below one of those, the build keeps the measured value and the disagreement is for a person to settle.

The value is not repaired: a `learn_skill` above `yellow_skill` (the client says Coarse Sharpening Stone is learn 75, yellow 40) is published as the source gave it; the build log lists them. Live build 1.60.1.71091 (trainer offers not available to that local build): k = 1, fitted on 1,816 recipes, absolute error mean 7.8, median 5, 90th percentile 20; 16 recipes above yellow. The estimate is weakest for trainer recipes, which the fit set (mostly recipe items) barely contains; when a trainer offer exists it replaces the estimate.

`recipes.learned_from`: `item` when a recipe item teaches the spell, `both` when a corroborated trainer offer also does, `trainer` otherwise. `trainer` therefore also covers a recipe nobody was seen to train: it is "no recipe item", not proof of a trainer.

**Trainers** (`trainers`, `trainer_spells`). Everloot `/api/corpus/public?kinds=trainer_seen`: 4,261 records in 9 pages with `installId`, `profession`, `recipe` (the recipe's name, in the install's language, no spell id), `requiredRank`, `costCopper`, `trainerNpcId`. No position, zone or faction is in a record. Corroboration: an offer (trainer, profession, recipe name) is kept at 2 or more distinct installs (`MinReporters`); cost and rank are kept only when 2 installs agree on the value. A recipe name links to a spell only when exactly one recipe of that profession carries it. Offers whose profession is not a client profession skill line name (some installs report Russian names: 12 offers for "Портняжное дело") are dropped. A trainer's zone is Everloot's `located_in` edge for the creature; `x`, `y` and `faction` are always null. Zone coverage could not be measured: the `/api/edges` request met a 429 (Retry-After 2,052 s) after the survey's trainer pages, and the earlier survey found no overlap between located creatures and other tables, so expect few trainers with a zone.

**Gathering** (`gathering_nodes`, `gathering_yields`). Everloot `object_sighting`: 0 records. Everloot `loot` records carry the gathering evidence: `lootType` `gather` with `sourceObjectId`, `sourceObjectName`, `gatherKind` (`chest`, `ore`, `other` seen; no `herb`), `mapId` (a UiMap id), `x`, `y` and items. In the first 500 of 24,996 loot records, 41 are gather windows (13 labelled ore). The client still has no node: `GameObjects` holds 0 chest-type objects, so `skill_required` is null on every row today. A node is kept as Mining or Herbalism from the client lock when the client names it, else from Everloot's `ore` or `herb` label; `chest` and `other` nodes are not kept. Node-zone pairs and yields need 2 distinct installs. The loot kind is 50 pages: more than the 30 requests an hour, so `wowc-data fetch` reads it only with `-loot` and the dataset builds these tables empty otherwise (0 rows live). Skinning has no table: the skinning rule is a curated note.

**Fishing** (`fishing_catches`). Same loot windows: a `fishing` `lootType` or `gatherKind` is what the parser reads. None appears in the first 500 loot records and the survey saw no fishing label; if Everloot carries fishing loot, it is in pages not read. Rows would carry zone, item, casts, catches and rate; 0 rows live.

**Disenchanting** (`disenchant_yields`). Everloot `/api/rollups/disenchant`, one request, no paging: 54 bands (item class armor or weapon, quality uncommon, rare or epic, item level range, `state` rated, short or none), each with materials (`itemId`, `chance`, `perDisenchant`, `min`, `max`). 7 bands are rated, 4 short; the rest have no materials. Materials are kept as given, for every band that lists any, with the band's state. Live: see the report.

**Curated notes** (`profession_notes` from `curated/professions.yaml`): advisor-default profession kinds, rank tiers (Apprentice to Artisan, skill caps 75 to 300, character levels 5, 10, 20, 35), pairings, feeders, special cases and the skinning rule of thumb, in our own words from conventional knowledge. The build checks every profession name against the client's profession skill lines.

Request budget: one `wowc-data fetch` now adds the `trainer_seen` pages (9) and the disenchant rollup (1) to the corpus fetch; the 429 wait of the shared client applies. Fetching the loot windows adds 50 more and is opt-in.

## Everloot unavailable: the build degrades

Everloot allows 30 requests an hour per address without a key, and the workflow runs from a shared CI address. A 429 asks for a wait (observed `Retry-After` 2,973 s) longer than the fetch's single-wait cap (30 minutes), so the fetch gave up and, until now, failed the whole workflow. `wowc-data fetch` now reads the drop rates and edges, the corpus and the disenchant rollup as three independent sources (`everloot.FetchAll`). A source that cannot be fetched after backoff prints a status line (`everloot <source>: UNAVAILABLE, the tables built from it are empty in this build: <error>`), caches nothing partial, and the fetch still succeeds. `build` reads a missing cache file as empty, so the tables built from that source (`loot_sources` Everloot rows, `quests_observed`, `vendor_sources`, trainers, gathering, fishing, `disenchant_yields`) are empty in that build and their manifest source reads version `unavailable`. Client-table data is unaffected. Reusing the last published rows instead of empty ones is not implemented. The next successful run restores the data.

## Everloot API key (2026-11-25)

When `EVERLOOT_API_KEY` is set, every Everloot request carries `Authorization: Bearer <key>` (OpenAPI `securitySchemes.apiKey`, https://everloot.app/api/openapi.json), pages ask for 5,000 records, and the loot windows (`-loot`) are fetched without the flag. The key is never logged; error text has it redacted. Without it the fetch behaves as before.

## Everloot data files export (bulk first)

Status: **usable under CC BY-SA 4.0, credited.** Documented at https://everloot.app/docs/api/data-files.

- Route: `https://data.everloot.app/latest.json` names the newest export's `index.json` by a path relative to that base. Each export is a folder that never changes, with one NDJSON file per dataset (`corpus`, `drops`, `edges`, `items`). Exports are made by hand, so the newest can be older than the live API.
- The fetch reads the index, validates it against Everloot's `bulkIndex` schema (a copy is embedded), downloads `drops.ndjson`, `edges.ndjson` and `corpus.ndjson` into `dist/cache/everloot/export/<folder>/`, and checks each file's SHA-256 against the index. A file already cached with the right checksum is not downloaded again. No API key is ever sent to the files host. `items.ndjson` is not read: the item names come from the client tables above.
- The export rows are the API rows, so they feed the same readers. A dataset the export holds no rows for (an export made while Everloot's storage was unreachable lists empty files) is paged from the API instead, with the key.
- No delta: the API's drops, corpus and edges routes have no time filter, so records newer than the export's `dataAsOf` cannot be asked for alone. Where the export has rows it is used alone and its age is recorded as `dataAsOf` in the manifest.
- Fallbacks, in order: the export; the API (with `EVERLOOT_API_KEY`); the earlier release's rows (carried forward). The manifest source version says which: `export <path> dataAsOf <date>`, `api dataAsOf <date>` or `carried-forward`.
- Credit: every table built from the export keeps "Data from Everloot (https://everloot.app), CC BY-SA 4.0." and, because the export's names come from the Warcraft Wiki (CC BY-SA 4.0), also "Names from the Warcraft Wiki (https://warcraft.wiki.gg), CC BY-SA 4.0." Game data is credited to Blizzard.

## Gathering gaps and item names (2026-11-25)

Checked against build `1.60.1.71091` (wago.tools) and Everloot's data files export `2026-10-19T06-40-12-328Z`.

- **Yields.** Besides the loot windows (two installs per item), `gathering_yields` now takes every item Everloot's corroborated drop rates give a kept gathering node (an `object` or `gathered` row with drops). Such a yield has `windows` = the rate row's kills, `reporters` from the row and `min_count`/`max_count` 0, because the rate rows hold no stack size; nothing is estimated. A node Everloot never saw looted in a zone has no row: `gathering_nodes` needs a zone and no allowed source places a node.
- **Skill.** `GameObjects` still has no chest or gathering-node object (1,521 decor, 3 type 48, 2 type 38), so no node reaches a `Lock`. `skill_required` and `profession` therefore also come from `curatedNodeSkills` (`internal/tables/gatherskill.go`): the published skill rank per exact English node name, used only where the client lock gave none. A node whose name is not listed keeps a null skill.
- **Item names.** Items 211422, 220688, 221021 and 236656 are in `Item` (classes 5 and 7) but have no `ItemSparse` row, and no `ItemSearchName` row; Everloot's `items.ndjson` carries class, slot and quality but no name, and its tooltip route answers 404 for them. No allowed source names them today. `wowc-data build` prints a WARNING and `wowc-data coverage` lists, per table, every item id used by `recipe_reagents`, `recipes.creates_item_id`, `vendor_sources` and `gathering_yields` that has no name in `items` or `names`. It never fails the build.

## Random suffixes (`random_suffixes`)

Random suffixes ("of the Eagle") are applied when an item drops, so they are not in `items`. The client keeps them in `ItemRandomProperties` and `ItemRandomSuffix`, with the enchantments they apply in `SpellItemEnchantment`. Credit: Blizzard game client data, retrieved via wago.tools; facts only (ids, names, stat ids, numbers).

**Build.** wago.tools has no `ItemRandomProperties` or `ItemRandomSuffix` export for build 1.60.1.71091 (nor 1.60.1.71037): the request answers "Table not found", as it does for current retail builds. The tables exist for 3.4.3.54261, so these three tables, and only these, are read from that build (`fetch.RandomSuffixBuild`), cached beside the dataset build's cache, and the table's manifest source names that build. The enchantment ids in the suffix tables belong to that build's `SpellItemEnchantment`, so it is read from the same build, never the 1.60.1 one.

Columns read: `ItemRandomProperties` and `ItemRandomSuffix` `ID`, `Name_lang`, `Enchantment_0..4` (and `AllocationPct_0..4`, required but not published: it is a share of the item's budget, not an amount); `SpellItemEnchantment` `ID`, `Effect_0..2`, `EffectArg_0..2`, `EffectPointsMin_0..2`. A suffix's stats are the enchants with `Effect` 5 (item stat), `EffectArg` being the stat type, the ids of `stat_types`. Resistance and spell enchants are not listed. Rows are grouped by table, name and set of stats; `ids` keeps every client id. `amounts` is filled only for the `properties` kind (`EffectPointsMin`), and is empty for the `suffix` kind. No level bands are published: the tables carry none for a suffix.

## Item stat amounts, armor and damage (computed, build 1.60.1.71091)

Superseding the survey above: the amounts are now computed from the client's own budget tables, by documented formulas (Operator ruling: documented formulas over client tables are allowed; nothing comes from a third-party site). Tables fetched in addition: `RandPropPoints`, `ItemArmorTotal`, `ItemArmorQuality`, `ItemArmorShield`, `ArmorLocation`, `ItemDamageOneHand`, `ItemDamageOneHandCaster`, `ItemDamageTwoHand`, `ItemDamageTwoHandCaster`, `ItemDamageRanged`, `ItemDamageThrown`, `ItemDamageWand`. Code: `internal/tables/itemvalues.go`.

- **Stat amount** = round(`StatPercentEditor_n` / 10000 x budget). Budget is `RandPropPoints` row (id = item level), column family by quality (`Good_` uncommon, `Superior_` rare, `Epic_` epic and above) and column index by inventory type (0: head, chest, legs, robe, 2H, ranged, thrown; 1: shoulders, waist, feet, hands, trinket; 2: neck, wrists, finger, shield, cloak, held-in-off-hand; 3: one-handed weapons and wands). Null for poor and common items, for a zero share, and for an item level with no row. Gem-socket cost is not subtracted (no socket cost table here).
- **Armor** = round(`ItemArmorTotal[ilvl][material]` x `ItemArmorQuality[ilvl][quality]` x `ArmorLocation[slot][material]`); material from the item subclass (cloth, leather, mail, plate); a robe uses the chest row; a shield uses `ItemArmorShield[ilvl][quality]`. Null for jewellery, relics, shirts, tabards and other zero-share slots.
- **Damage**: `ItemDamage*[ilvl][quality]` damage per second (table by slot: one-hand, two-hand, ranged, thrown or wand; the caster variants when ItemSparse flag word 1 has 0x200) x `ItemDelay`/1000 = average; `dmg_min` = round(avg x (1 - v/2)), `dmg_max` = round(avg x (1 + v/2)) with v = `DmgVariance`. Item level is ItemSparse `ItemLevel`; no level-scaling curve is applied.

Items 727 and 15477 are in the `Item` table but have no `ItemSparse` row (no name, level or stats), as do 12,607 other `Item` ids; the dataset keeps one row per ItemSparse row, so they cannot be added without inventing a name.

## Weapon skills and Weapon Masters (build 1.60.1.71091)

**weapon_skills** is read from the client: `SkillLine` rows with `CategoryID` 6 (weapon skills), joined to `SkillRaceClassInfo` by `SkillID` and to `ChrClasses` by the `ClassMask` bit of the class (class id n is bit n-1; mask -1 is every class). A class with a row can learn the skill (`learnable`); a row with `Availability` 1 means the class starts knowing it (`default_known`), for at least one race, since the race masks are not published. `MinLevel` is the lowest level across the class's rows (Polearms 20). Defense (95), Dual Wield (118), Unarmed (162) and Feral Combat (3014) are left out. The client names lines 43, 44 and 54 "Swords", "Axes" and "Maces"; the table calls them One-Handed Swords, One-Handed Axes and One-Handed Maces to match Two-Handed Swords, Axes and Maces. Code: `internal/tables/weaponskills.go`.

The client agrees with the Forever rules: Priests list Daggers, One-Handed Maces, Staves and Wands (Staves learnable, not known at creation); Rogues list One-Handed Axes; Druids list Polearms at level 20; Shamans list Two-Handed Axes and Two-Handed Maces, rows flagged 384 rather than 128 (read as "no talent needed"; the flag's meaning is not documented). No row was found where the client and the guides disagree.

**weapon_masters** is a curated fact table (`curatedMasters` in `internal/tables/weaponskills.go`): the client tables hold no trainer offers, and the Everloot trainer offers cover professions only. NPC ids, positions (UiMap ids and map percentages) and the skills each master teaches come from the public Wowhead Classic NPC pages, "Teaches" list of each `npc=<id>`: facts only, no text. Training costs (10 silver; Polearms 1 gold) and levels (Polearms 20) are the Forever rules. Places (Valley of Honor, Lower Rise, War Quarter) are as in the Forever guides; the Alliance masters have none, as no source gave one. A master teaching a skill missing from `weapon_skills`, or whose id is in `npcs` under another name, is dropped at build.

Differences from the brief: Sayoc's list on the source page has no Staves (only Hanashi's does, in Orgrimmar), so the table follows the page. The client shows no Forever-only masters. The Alliance masters are Buliwyf Stonehand (Ironforge), Ilyenia Moonfire (Darnassus) and Woo Ping (Stormwind). Hanashi and Sayoc share a position on the source pages.

## Profession leveling routes (wow-professions.com WoW Forever guides)

**Reference chosen by the Operator.** All profession skill-up advice follows the efficient paths of the WoW Forever leveling guides on wow-professions.com (`https://www.wow-professions.com/forever/<profession>-leveling-guide`, credited in the README and in each release's notes). The guides' own words are not copied: only facts are stored (skill ranges, recipe names, craft counts, materials per craft, vendor and trainer names, level and cost requirements), and the short `notes` are ours.

**Pages read** (fetched over HTTP, `fetched_at` in the file): Alchemy, Blacksmithing, Enchanting, Engineering, Herbalism, Leatherworking, Mining, Skinning, Tailoring, Cooking, First Aid and Fishing. Every page was reachable, so every profession has a route. Camping and the Fishing and Cooking combined guide are not read; Lockpicking has its own section below.

**How it is built.** `scripts/extract_routes.py` turns the saved pages into `curated/profession_routes.json` (names and numbers, reviewed in the pull request). The build (`internal/tables/profroutes.go`) resolves the names: a recipe by profession and name against `recipes` (two recipes sharing a name are told apart by the yellow skill, else left null), a material by name against `items`, a vendor or trainer by name against `trainers` and `npcs`. A name that matches nothing, or more than one, keeps a null id, the row stays so the advisor can skip it, and the build prints it. The build also prints any gap in a main route.

**Reading the routes.** The guide's per-range order is kept: option 0 is what the page lists first for a range (the main route); later blocks that cover a range already covered are alternatives (option 1, 2, ...), with `alternative_of` naming the main step each replaces. The guides give a total per step ("50x Enchant Chest - Inferior Stamina - 50 Strange Dust"); the table stores the count per craft (1 Strange Dust), rounded where a total does not divide by the crafts (the step's note says so). Two exceptions to "first listed": Blacksmithing 270-300, where the page lists plans that are world drops first, keeps the Imperial Plate quest recipes on the main route; First Aid 1-75 keeps the bandages, as the rest of its route does. Herbalism, Skinning and Fishing have gathering steps (zones and, for Skinning, mob levels in the notes) and Mining has gathering steps plus the smelting shortcut as alternative craft steps. Gathered items carry a count of 0.

**profession_tiers** holds the trainer-tier facts the guides give: the level and cost of Expert (level 20, 50 silver) and Artisan (level 35) ranks and where they are learned (Expert Enchanting: Hgarth in Stonetalon Mountains for Horde, Kitta Firewind in Elwynn Forest for Alliance; Artisan Enchanting: Annora in Uldaman), the Journeyman trainers by city, and the books and quests that open Expert and Artisan Cooking, First Aid and Fishing. The Apprentice rank has no requirement.

**Re-reading the pages.** The guides change between reads: `scripts/extract_routes.py` run on a fresh save of the twelve pages (2026-11-26) changed Alchemy (a Philosopher's Stone step at 225-235), Engineering (the 280-300 Thorium Tube step is now 286-300 after eight Thorium Widgets), Leatherworking and Tailoring (alternative blocks split or renumbered) and First Aid (47 Runecloth Bandages, not 44), and `curated/profession_routes.json` was regenerated from it. A trainer both factions share (Daeann Steelwind on Zephras Isle) is listed under each faction on the page and is kept as one `profession_tiers` row. Every craft step's materials were checked against the client's `recipe_reagents` (210 steps, no difference in item or count, in either direction).

**Versioning.** The dataset version is the game build; a content change is published as a new revision, a hash of `curated/`, `internal/`, `cmd/` and `schemas/` (docs/releases.md), so adding these two tables and the curated file bumps the revision with no manual step.

## Lockpicking route and lock skills (`lockpicking_routes`, `lock_requirements`)

**Reference chosen by the Operator.** Lockpicking skill-up advice follows the WoW Forever Lockpicking leveling guide on wow-professions.com (`https://www.wow-professions.com/forever/lockpicking-leveling-guide`, credited in the README and in each release's notes), as the profession routes do. Only facts are stored (skill ranges, places, object names, the guide's object links); the short `notes` are ours and no page prose is copied. The page was fetched over HTTP on 2026-12-06 (`fetched_at` in `curated/lockpicking_routes.json`) and read by hand: it is eight steps, so there is no extraction script.

**Lockpicking is not a crafting profession.** It has no recipes, materials, tiers or trainer ranks, so it is not in `profession_routes` or `profession_tiers` (a test keeps it out of both). Its cap is **5 x character level, up to 300** (100 at level 20, 150 at 30, 200 at 40, 225 at 45, 300 at 60): a rogue cannot raise it past the cap without levelling the character. That fact is a `profession_notes` row (section `rules`, topic `lockpicking`, in `curated/professions.yaml`), and each `lockpicking_routes` row carries `min_level`, the level at which its top is reachable. The guide's own max-skill table (20/100, 30/150, 45/225, 60/300) is stored as `cap_checkpoints` and the file fails to load if one breaks the 5 x level rule.

**`lockpicking_routes`.** One row per step: `skill_from`, `skill_to`, `faction` (`horde`, `alliance`, `both`), the zone (`zone_id` = the `ui_maps` zone map, matched by name; the build **fails** if a place's zone matches no map or several), the subzone (`areas`, matched by name under the zone's own area, ignoring a leading "The": the page's Zoram Strand is the client's "The Zoram Strand"), `place_name` as the page words it, `object_name`, `object_ids`, `alternative_of` and `notes`. The 1-100 band differs by faction (Horde: the ship near Ratchet in The Barrens; Alliance: Practice Lockboxes north of Lake Everstill in Redridge Mountains); every other band is for both. Alternatives: the in-water Waterlogged Footlockers at Zoram Strand (openable from 110) beside the shore ones, and Lost Rigger Cove in Tanaris beside The Slag Pit for 225-300. Each faction's main steps cover 1-300 without a gap; the build prints any gap and any step starting more than 5 below a matching `lock_requirements` skill (none today: no step's object name is a lockbox item).

**Objects do not resolve.** `object_ids` are the chest-type (`TypeID` 3) `GameObjects` rows of that exact name. The 1.60.1 client's `GameObjects` holds none (1,521 decor, 3 type 48, 2 type 38; see the gathering section), so every `object_ids` list is empty and the build reports each object. The guide's links give Wowhead object ids for the two Waterlogged Footlocker kinds (179487 shore, 179489 water); they are kept in the curated file as `page_object_ids` and only checked against the client, which does not have them, so they are not published. Nothing is invented to fill the gap.

**`lock_requirements`.** Read from the client: `ItemSparse.LockID` (a column the build now requires) joined to `Lock`, whose slot of `LockType` "Pick Lock" (id 1) with `Type_n` 2 (a skill slot) gives `Skill_n`. 29 items carry a `LockID`; 27 have a Pick Lock slot, and those are the rows (Battered Junkbox lock 5 needs 1, Worn Junkbox lock 24 needs 70, Sturdy Junkbox lock 61 needs 175, Heavy Junkbox lock 599 needs 250, Iron Lockbox 70, Strong Iron 125, Steel 175, Reinforced Steel 225, Thaurissan Family Jewels 275). Thieven' Kit (lock 57) only "opens" and has no Pick Lock slot, and Dream Journal has none either, so they have no row. The object side of the table is the same join on `GameObjects.PropValue_0` and is empty for the reason above, which is why a lockable object such as a footlocker has no requirement here. A requirement is never inferred from the guide's bands. Two rows are client placeholders above the 300 cap: Rogue's Diary (5000) and "[DNT] Super Strong Lockbox" (305); Deprecated Test Strongbox is a client test item too. They are kept as the client has them.

**Versioning.** The dataset version is the game build and a content change is a new revision (a hash of `curated/`, `internal/`, `cmd/` and `schemas/`), so adding these tables and the curated file bumps the revision with no manual step; the manifest lists both new tables with their sources.

## UI maps (`ui_maps`)

One row per `UiMap` row of the client, so no `ui_map_id` is shown as a bare number. Columns read: `UiMap` `ID`, `Name_lang`, `ParentUiMapID`, `Type`; `UiMapAssignment` `UiMapID`, `MapID` (a new fetched table). `type` labels the client's `UiMap.Type` enum (0 cosmic, 1 world, 2 continent, 3 zone, 4 dungeon, 5 micro, 6 orphan; `type_id` keeps the number, and a value outside the enum is labelled "unknown"). `instance_map_id` is the `MapID` of the UiMap's lowest-id assignment that points at a dungeon or raid in `instances`; null otherwise. A zero parent is null. Every row is kept, including any with an empty name; `make dataset` does not drop them. The enum labels are from the public documentation of that enum, not checked against every row of this client.

## Areas (`areas`) and the Forever-place guard

`areas` is one row per `AreaTable` row (`ID`, `ZoneName`, `AreaName_lang`, `ContinentID`, `ParentAreaID`), with `ui_map_id` from the lowest-id `UiMapAssignment` whose `AreaID` is that area. It exists because the client names a zone's subzones (Riverglades 16591: Farholde Keep, Powderfuse Port, Krol'dok Stronghold's exterior, ...) only in `AreaTable`; `ui_maps` holds the zone map (2548) and `instances` the dungeon (Map 3039), but no table had area ids. `ContinentID` is 0 for every Riverglades row, so `continent_map_id` is null there.

`make dataset` fails when a build from 1.60.1.71037 on lacks, or renames, any of: ui_map 2548 Riverglades, area 16591 Riverglades, area 16724 Farholde Keep, area 16727 Powderfuse Port, instance Map 3039 Krol'dok Stronghold (`foreverPlaces` in `internal/tables/areas.go`). No filter of the pipeline drops Forever-only maps; the guard keeps it so.

**Content gap (DATA-050).** The client has no zone column for quests: `QuestV2` rows (6,626) carry no area, and `QuestPOIBlob` holds 57 rows, none on uiMap 2548. Forever's creature table (`Creature`, 189 rows) holds no Riverglades creature. Riverglades quests and NPCs therefore come only from Everloot's observed corpus (`quests_observed`, `npcs` zone placement), which fills as players report them; at this build the corpus endpoint answered HTTP 429 from the build machine, so none was read.

## Map bounds (`map_bounds`)

One row per zone-type `UiMap` (`Type` 3) that has a `UiMapAssignment` with a world rectangle, so the app can see where two zones meet. Columns read: `UiMap` `ID`, `Name_lang`, `ParentUiMapID`, `Type`; `UiMapAssignment` `ID`, `UiMapID`, `MapID`, `Region_0`/`Region_1` (one corner, x and y) and `Region_3`/`Region_4` (the opposite corner). The world rectangle is the lowest-id assignment of the map with a non-empty rectangle; the corners are stored as min and max. Coordinates are the client's: larger x is further north, larger y further west. `world_map_id` is the assignment's `MapID`. The continent is the nearest `Type` 2 ancestor via `ParentUiMapID` (1415 Eastern Kingdoms, 1414 Kalimdor; Riverglades 2548 hangs off 1415); the four `continent_*_pct` columns place the zone on that continent's own assignment rectangle (same `MapID`), left and top at 0, derived by `(continent edge - zone edge) / continent span * 100`. They are null where the continent has no assignment on that Map. Forever-only zones are included.

`make dataset` fails when a zone map whose continent is assigned to Map 0 or 1 has no row (`CheckMapBounds`). Zone-map rectangles in the client are the zone's bounding box, so neighbouring zones can overlap by a little; Duskwood and Redridge Mountains overlap in a corner.

## Trainer offers, trainer names and places (2026-11-30)

Why `trainer_spells` was short and `trainers` had no names, found by reading all 6,084 `trainer_seen` records (dataAsOf 2026-11-30T19:11Z; 32 installs; Everloot, CC BY-SA 4.0):

- **Other languages.** 1,417 records name their profession in the install's own language (French "Forge" is Blacksmithing: 488 of Blacksmithing's 564 records; "Couture", "Портняжное дело" and "Travail du cuir" are Tailoring and Leatherworking). The build dropped every offer whose profession was not an English client skill line name, so most Blacksmithing evidence never counted. The records of newer clients carry `skillLineId` (2,601 records) and `spellId` (931), which do not depend on the language. A record is now read by its skill line id (the client's `SkillLine` name, through the recipes' `skill_line_id`), else by its English profession name; a recipe by its spell id when that is a recipe of the profession, else by its English name when exactly one recipe of the profession carries it. A recipe named only in another language, with no spell id, still cannot be matched and is dropped. 189 records name no trainer and are dropped, as before.
- **Corroboration per trainer is too strict for trainers.** An install opens one or two trainers, so 1,795 of the 2,558 distinct offers (trainer, profession, recipe) were seen by one install only. That a recipe is a trainer recipe is as well shown by one install seeing it at each of two trainers of the profession as by two installs seeing it at one trainer; which trainers teach it is then one install's word per trainer. An offer is now kept when at least two installs saw this trainer offer it, or when one install saw this trainer offer it and at least two saw trainers of the profession offer the same recipe (`trainer_spells.profession_reporters`, always 2 or more; `reporters` stays the installs at this trainer, so 1 marks a trainer vouched for by one install). Cost and skill are still published only when two installs agree on the value, at the trainer or else across the profession's trainers. A recipe seen by one install in all is still left out: that is one install's word.

Effect on the 2026-11-30 corpus (build 1.60.1.71139, same cache, before and after): `trainer_spells` 730 to 2,252 rows (language alone gives 763; the rest is the profession rule), `trainers` 59 to 137 rows, `trainers.name` set on 0 to 76 and `zone_name` on 45 to 59, `x` and `y` on 0 to 59; recipes with a trainer offer: Alchemy 22 to 31 of 47, Blacksmithing 22 to 39 of 98, Engineering 28 to 38 of 73, Leatherworking 63 to 72 of 105, Tailoring 65 to 72 of 109, Enchanting 47 to 51 of 69 (recipes marked `trainer` or `both`).
- **Names and places.** The client's `Creature` table holds 309 of the creatures the dataset knows, almost none of them trainers, and the drop rows name creatures that drop loot, not trainers, so `trainers.name` was null on every row. Everloot's NPC page tool (`GET /api/tools/npc_page?npcId=`, https://everloot.app/schema/mcp/npc_page.json) returns "the agreed name, the agreed map pins": a name or a pin needs 3 installs agreeing, a pin is a UiMap id with a position in percent, "no copied spawn list". `wowc-data fetch` asks it once for each creature named by a trainer record (one request each, 2 s apart, no key; it is not counted in the 30 requests an hour of the corpus pages) and caches the answers as `dist/cache/everloot/npc_pages.json`. The build adds an `npcs` row (id and name only, `name_source` "everloot npc page") for each creature it names that the client and the drop rows do not, and fills a trainer's zone from the pin's map when `located_in` places it nowhere, and `x`, `y` from the pin when the pin is on the trainer's zone map. Creatures nothing is agreed on keep a null name and place; faction is still null (no allowed source). Of the 166 creatures the 2026-11-30 records name, 85 had an agreed name and 65 an agreed pin.
- **A 429 no longer throws the corpus away.** `FetchCorpusWith` asks the API kind by kind and keeps each finished kind in `dist/cache/everloot/corpus-<kind>.part.json` until the corpus is complete, so a fetch stopped by the hourly limit resumes with the rest on the next run. The trainer records are asked for first.

Left unresolved, and why (numbers in the mission report): trainer recipes no install has reported twice; guide patterns for skill 285-300 (Blacksmithing, Leatherworking, Tailoring) whose item has no vendor, trainer or drop row in Everloot or the client tables; trainers no 3 installs name or place; Alliance trainers (32 installs, almost all Horde). No Wowhead, Questie or other third-party database is read for any of it.
