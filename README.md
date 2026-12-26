<img src="assets/icon.svg" width="64" height="64" alt="">

# orca-prusa-profiles

This tool converts PrusaSlicer profile bundles to an OrcaSlicer vendor directory. It reads the INI bundles of PrusaSlicer 2 and the YAML bundles of PrusaSlicer 3. It then slices a test model with the two slicers and compares the G-code.

## Use

Install [mise](https://mise.jdx.dev), Python 3 and Git. Then run:

```sh
mise run sources   # get the Prusa bundles and the OrcaSlicer profiles
mise run convert   # write the profiles into build/orca
mise run verify    # compare the two slicers
```

- `build/orca` is an OrcaSlicer checkout. Its `git diff` is the content for a pull request.
- `convert` increases the vendor version, writes the preset identifiers, and runs the OrcaSlicer profile check.
- `convert` also writes a comparison with the current OrcaSlicer profiles into `build/report`: the machine mapping, the changed values, and the setting mapping.
- `verify` uses the binaries in `PRUSA_SLICER` and `ORCA_SLICER`. It writes one comparison for each case into `build/verification`.
- `mise run verify -- -focus print` slices each process one time. `-focus filament` does the same for each filament.
- `mise run verify -- -names 'CORE One' -keep-gcode` slices only the matching presets and keeps the G-code files.
- `mise run verify -- -supports` slices with automatic supports.
- GitHub Actions runs `test`, `sources` and `convert`. Extract its `orca-prusa-profiles` artifact into the `resources` directory of OrcaSlicer.
- The page of the CI run shows the summary of the comparison. The `conversion-report` artifact has all the files.

For PrusaSlicer 3, use the vendor file and its configuration:

```sh
go run ./cmd/orca-profiles convert -config bundles/prusa-3.yaml \
  -source <PrusaSlicer>/resources/presets/prusa-research-fff/PrusaResearch/vendor.yaml \
  -profiles build/orca/resources/profiles -links build/links-3.json
```

## How the conversion works

| Stage | Package | Function |
|---|---|---|
| Read | `internal/repository/prusaini`, `prusayaml` | Resolves the inheritance and finds the compatible printers of each preset |
| Translate | `internal/service/convert` | Changes names, values and G-code with `rules.yaml` |
| Adjust | `internal/service/adjust` | Makes the intentional changes for one vendor |
| Write | `internal/repository/orcatree` | Reads the existing vendor directory, and writes the new one with shared base presets |
| Compare | `internal/service/compare` | Compares the old and the new profiles, and makes the Markdown report |
| Verify | `internal/service/verify`, `internal/gcode` | Runs the two slicers and compares speed, flow, fan, acceleration and G-code blocks |

- **An unknown setting stops the conversion.** `internal/service/convert/rules.yaml` contains a rule for each setting, or the reason why OrcaSlicer cannot use it.
- **A new setting needs two lines.** Add its type to `internal/schema/prusaslicer.json`, and add a rule or a reason to `rules.yaml`.
- **Defaults are explicit.** When a bundle does not contain a setting, the converter writes the PrusaSlicer default.
- **The profiles replace the OrcaSlicer profiles without a change in the names.** A preset keeps its OrcaSlicer name when Prusa has the same product for its printers. A preset without a Prusa source stays unchanged.
- **One preset can become more than one.** This occurs when the value depends on the printer, for example the wipe distance.

The converter keeps each value. It changes a value only for a different unit or meaning, when the change gives the exact result of PrusaSlicer:

- `filament_max_volumetric_speed` includes the extrusion multiplier. OrcaSlicer applies the multiplier before this limit.
- `filament_shrink` is the remaining size, not the compensation.
- An acceleration of 0 becomes the acceleration that PrusaSlicer uses in its place.
- `wipe_distance` comes from the retraction and the travel speed, because PrusaSlicer has no such setting.
- A printer with one tool is a single extruder multi-material printer without ramming in OrcaSlicer. A color change (`M600`) is a manual filament change there. The converter adds a retraction after `M600`, because OrcaSlicer pushes the tool change retraction back after it.
- In the start G-code of a printer with one tool, `[0]` becomes `[initial_tool]` for the filament values. OrcaSlicer can start with a different filament slot.
- The recommended nozzle temperature range includes all the filaments of the material. OrcaSlicer blocks a print when a temperature is not in the range of the other filament.
- `ooze_prevention` is off for a printer with one tool, because PrusaSlicer ignores it there.
- When the slowdown for cooling is off, the two layer time limits are 0.
- `filament_flush_volume` has no OrcaSlicer setting. The filament notes contain `FLUSH_VOLUME=<volume>;`, and the tool change G-code reads this text.
- A high flow nozzle becomes the `High Flow` nozzle type. A filament for the two nozzle types has the same value two times.
- An OrcaSlicer setting without a PrusaSlicer equivalent gets the value that switches its function off or that PrusaSlicer uses internally.

## Configuration of a bundle

The converter has no vendor data in its code. A file in `bundles/` contains this data:

| Key | Function |
|---|---|
| `vendor`, `model_family` | OrcaSlicer vendor and family |
| `prusaslicer` | Format of the bundle: 2 or 3 |
| `scope` | Excluded printer models and permitted filament vendors |
| `models` | OrcaSlicer name of each printer model |
| `preset_groups` | Words in a printer name that make a different model |
| `print_names`, `filament_names` | Rewrites for the preset names |
| `ignored_settings` | Settings of other slicers that PrusaSlicer ignores, with a reason |

## Changes for Prusa

`internal/service/adjust/prusa.go` contains all the intentional differences from the bundle. Each one is a function that changes the converted profiles, with a name and a reason in the list at the top.

- **To add one:** write a function with the helpers `set`, `replace` and `prepend`, and add it to the list.
- **An outdated change stops the conversion.** This occurs when no preset matches, or when the G-code does not contain the text.
- The conversion report shows each change, its reason, and the number of presets.

## Known differences between the slicers

OrcaSlicer has no equal setting in these cases, or its engine works differently:

- **Cooling:** OrcaSlicer measures the layer time with acceleration. PrusaSlicer uses only the speed. Thus the slowdown and the fan speed are different on short layers.
- **Slowdown order:** PrusaSlicer can slow the infill first (`cooling_slowdown_logic = consistent_surface`). OrcaSlicer slows all features.
- **Crossing infill:** PrusaSlicer can limit the speed of patterns such as grid for each filament. OrcaSlicer prints them with the full infill speed.
- **Purge multiplier:** PrusaSlicer has a purge multiplier for each filament. OrcaSlicer purges the full volume.
- **Overhangs above soluble supports:** PrusaSlicer does not detect these overhangs. OrcaSlicer does.
- **Lift:** PrusaSlicer lifts up to 1.5 mm, and less on a short travel. OrcaSlicer always lifts to the full height. Thus the lift is `retract_lift`, 0.2 mm for a 0.4 mm nozzle. The INDX printers keep the maximum, because their tool change G-code reads it.
- **First layer of supports:** OrcaSlicer prints it with `initial_layer_infill_speed`. PrusaSlicer uses the lower first layer speed.
- **Infill above bridges:** PrusaSlicer has `over_bridge_speed`. OrcaSlicer prints this infill with the solid infill speed.
- **Fan on overhangs:** OrcaSlicer has one fan speed for overhangs and bridges. PrusaSlicer has a fan speed for each overhang angle.
- **Stuck filament detection:** PrusaSlicer adds `M591` before and after the ramming of the XL. OrcaSlicer has no such command.
- **Inner walls on overhangs:** OrcaSlicer applies an overhang speed in percent to the inner wall speed. PrusaSlicer applies it to the outer wall speed.
- **Bottom surfaces on soluble supports:** OrcaSlicer prints them with `initial_layer_infill_speed`.
- **Ironing:** OrcaSlicer uses the default acceleration. PrusaSlicer uses the acceleration of solid infill.
- **Short travels:** PrusaSlicer has a lower acceleration for a short travel to an outer wall.
- **Print time:** OrcaSlicer adds a fixed 260 s for `G29`.
- **Probe area:** OrcaSlicer adds the skirt distance to the first layer area when the skirt has no loops.
- **Prime tower:** PrusaSlicer keeps the last acceleration on the tower. OrcaSlicer uses the default acceleration.
- **Chamber:** The CORE One without INDX also waits for a chamber temperature above 35 °C without a minimum. PrusaSlicer waits only with a minimum. Prusament filaments wait as in PrusaSlicer.
- **Soluble supports:** OrcaSlicer labels the lowest interface layer as support.

## Development

```sh
mise run test
```

`internal/schema/prusaslicer.json` and `orcaslicer.json` contain the option types of the two slicers.
