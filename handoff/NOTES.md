# Handoff notes

Temporary directory, committed only to move the work. Delete `handoff/` when its content is in the README or in the bundle configuration.

## Goal and decisions
- Convert PrusaSlicer bundles (INI 2.x and YAML 3.x) to a full OrcaSlicer vendor tree. The result can become an OrcaSlicer PR.
- The engine has no vendor data. All Prusa data goes into `bundles/prusa.yaml`.
- Create the values again from Prusa. Keep the names of existing Orca presets.
- Filament vendors: `Prusa Polymers`, `Generic`, `Made for Prusa`. Printers: MK3 and newer. Exclude MK2.5S, MK2.5, MK2.5SMMU2S, MK2.5MMU2, MK2S, MK2SMM.
- The user wants identical profile values and G-code with minimal variance between the two slicers.
- The user wants no contact until a full, tested set exists.
- Do not commit or push. README.md and assets/icon.svg were staged before this work.

## State
- Compiles (`go vet ./...`), and the tests of `internal/gcode` and `internal/repository/prusayaml` pass.
- Complete: `internal/domain`, `internal/schema`, `internal/condition`, `internal/repository/prusaini`, `internal/repository/prusayaml`, `internal/gcode` (Analyze, Compare).
- Written, but never run: `internal/service/convert/*`, `internal/repository/orcatree/*`. Expect faults.
- INI 2.5.20 in scope: 36 models, 238 printers, 550 prints, 923 filaments.

## Next steps
1. Write `bundles/prusa.yaml` (see "Bundle configuration").
2. Replace the temporary `cmd/orca-profiles/main.go` with cobra + fx (`internal/controller/cli`): convert, verify, compare. After a write, read the tree back and compare it with the library.
3. Set `Library.Version` with `orcatree.NextVersion` (main has 02.04.00.27). Remove old preset files from the output vendor directory before the write.
4. In `prusaini.readModel`, use `<model id>_thumbnail.png` when the model has no thumbnail.
5. In `prusayaml`, set the 3.0 defaults that differ from 2.x: brim_width 5, brim_type no_brim, first_layer_extrusion_width 150%, first_layer_height 0.2, support_material enforcers_only. Map `pressure_advance` and `pressure_advance_value` to `enable_pressure_advance` and `pressure_advance`. Other 3.0 keys need a rule or a drop reason.
6. Generate, then run the Orca profile tool and the validator. Correct the faults.
7. Slice the same models in the two slicers. Compare, correct the rules, and do it again.
8. Test the YAML input and one non-Prusa INI bundle.
9. Add tests (each behavior one time), mise.toml, .gitignore, README (STE), and a report of the dropped settings from `rules.yaml`.
10. Final report: STE, results with a chart, known variance, conflict with PR #18478 (related: #17530, #18353, #18354, #18428), line counts for code, tests and generated files.

## Tools
- `handoff/setup.sh <dir>` gets the sources again. The Python helpers take that directory as their first argument (`python3 -I`). Exceptions: `an/oflat.py` is a module, `an/flat.py <Prusa dir> <kind> <name>`. Two helpers contain the old macOS project path (`py/orcaschema.py` output argument, ad hoc scripts), so pass paths explicitly.
- `an/a.py` makes `resolved.json`. `py/o.py <dir> <key>...` prints Orca option definitions. `py/orcaschema.py <dir> <out>` makes `internal/schema/orcaslicer.json`. `py/schema.py` needs `cli/defaults.ini` (`PrusaSlicer --save`) and `src/ps298/PrintConfig.cpp`.
- Orca validator (Linux): release `nightly-builds`, asset `OrcaSlicer_profile_validator_Linux_Ubuntu2404_nightly`. Flags `-p <resources/profiles> -v <Vendor> -l 2`, `-f` (filament subtypes), `-s` (slice). Use the whole tree without `-v` for the system and `-f` runs.
- Profile tool: `python3 scripts/orca_profile_tool.py normalize`, `update-index`, `generate-id`, `check`, in this order. Also `legacy-compat --base <v2.4.2 profiles>`. The check needs `resources/printers`.
- Orca CLI: `orca-slicer --datadir <dir> --debug 2 --slice 0 --arrange 0 --load-settings "m.json;p.json" --load-filaments f.json --outputdir out model.stl`. The JSON files must be flat, without `inherits`. `--arrange 1` puts the part near the center.
- PrusaSlicer CLI: put the INI in `<datadir>/vendor/PrusaResearch.ini`, and write `<datadir>/PrusaSlicer.ini` with `version = 2.9.8`, then `[vendor:PrusaResearch]` and `model:COREONE = "HF0.4"`. Then use `--printer-profile`, `--print-profile`, `--material-profile`, `--save flat.ini`, and after that `--load flat.ini --binary-gcode=0 --export-gcode --center X,Y --output out.gcode model.stl`.
- The macOS copies of the slicers do not move. OrcaSlicer: release `nightly-builds`, asset `OrcaSlicer_Linux_AppImage_Ubuntu2404_nightly.AppImage`. PrusaSlicer: the 2.9.8 GitHub release has only Windows and macOS files. NOT CHECKED: Flathub `com.prusa3d.PrusaSlicer` (look at its version), or a build from the 2.9.8 source. The user must permit a new system package.

## Bundle configuration
- `models`: COREONE "Prusa CORE One", COREONEMMU3 "Prusa CORE One MMU3", COREONEL "Prusa CORE One L", COREONELMMU3, COREONE_INDX8T "Prusa CORE One INDX 8T", COREONE_INDX4T, COREONEL_INDX8T, COREONEL_INDX4T, COREONEOAK "Prusa Signature Oak", MK4S, MK4SMMU3, MK4IS "Prusa MK4", MK4ISMMU3 "Prusa MK4 MMU3", MK4 "Prusa MK4 Non-IS", MK3.9*, MK3.5, MK3.5MMU3, MINI, MINIIS "Prusa MINI IS", XLIS "Prusa XL", XL2IS "Prusa XL 2T", XL5IS "Prusa XL 5T", XL/XL2/XL5 "... Non-IS", XLP1T "Prusa XL+", XLP2T, XLP5T, MK3, MK3S, MK3MMU2, MK3SMMU2S, MK3SMMU3.
- `preset_groups: [Single]`. `model_family: Prusa`.
- An HF variant gets its own model only when the same nozzle size exists without HF. The code does this. Names match existing names without case and spaces, and without "Prusa" after "@".
- `print_names`: remove " ★"; COREONELINDX -> Prusa CORE One L INDX; COREONEINDX -> Prusa CORE One INDX; COREONEL -> CORE One L; COREONE -> CORE One; legacy `@MK4 x` -> `@MK4 Non-IS x` before MK4IS -> MK4; legacy `@XL x` -> `@Prusa XL Non-IS x`; XLIS -> Prusa XL; XL+ -> Prusa XL+; `@x nozzle MK3` and `@0.8 nozzle` -> `@MK3S x`; `@MK3` -> `@MK3S 0.4`; `@x nozzle MINI` -> `@MINI x`; `@MINI` -> `@MINI 0.4`; MK3.5MMU -> MK3.5 MMU3.
- `filament_names`: Generic FLEX -> Generic TPU; Generic and Prusa products get `@Prusa ...`; Prusament gets `@...`; PG -> Nextruder; PGIS -> Nextruder IS; `@HF0.4` -> `@Nextruder HF 0.4`; no suffix: Generic -> `@Prusa`, others -> `@MK3S`; `@MMU x nozzle` -> `@MK3S MMU x`.
- `overrides`, with a reason each: printer_structure (corexy for CORE One and XL, i3 for MK), nozzle_type hardened_steel, extruder_clearance_height_to_lid (MK4 140, CORE One 50, XL 21, INDX 33), printer_notes marker `PRINTER_MODEL_MK4` when the notes have RAMMING_EXTRA without it (Orca WipeTower2 needs it for cold ramming on MMU).
- `patches`: INDX change_filament_gcode `{if retract_length_toolchange[current_extruder] == 0}` must become a test of `e_retracted[current_extruder] < retraction_length[current_extruder]`, as in PR #18478.

## Facts that affect the rules
- Prusa uses first_layer_infill_speed for solid infill only. Orca uses initial_layer_infill_speed for all features except walls and brim.
- Prusa limits crossing infill patterns with filament_infill_max_crossing_speed. The rule applies the limit of the default filament to sparse_infill_speed.
- small_perimeter_threshold must be 6.5, min_width_top_surface 100%, thick_internal_bridges 1.
- Open point: lift. The Prusa ramp follows the 1 degree slope, so a short travel lifts less (mean 0.19 mm). Orca always lifts to z_hop. The rule uses travel_max_lift. Measure this against retract_lift.
- Open point: Prusa adds M141/M191 when the start G-code has none and the chamber temperature is not 0. The rules set activate_chamber_temp_control 0.
- Orca variables: `[layer_num]` has the same values in the two slicers. `print_settings_id` patterns become a list of the new print names.
- Remaining engine differences: consistent_surface slowdown, 250 mm/s2 for short travels, 260 s for G29 in the Orca time estimate, retraction count +12% (cause unknown), support layer count.
- After the manual corrections on one CORE One case: path 0.0%, filament -0.7%, width -0.6%, mean speed +2.2%.
- The 2.9.8 source is in `src/ps298src/src/libslic3r`. The helpers expect `src/ps298/PrintConfig.cpp`.
