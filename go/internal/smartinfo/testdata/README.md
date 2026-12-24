# smartinfo testdata

All fixtures here are **synthetic** and were written for these tests. No real
computer name, user name, report file, serial number or key is included. Model
names and the general layout follow public CrystalDiskInfo output; serials,
counters and attribute tables are made up and must not be treated as a real
machine's data.

| Fixture | Purpose |
| --- | --- |
| `two_disks.txt` | Main realistic fixture: UTF-8 / LF, two SATA disks, one `Good (98 %)` and one `Caution (0 %)` (normalised to `warning`). Includes Controller Map, Disk List, S.M.A.R.T. tables and IDENTIFY/SMART_READ_DATA dumps that must be ignored. |
| `nvme.txt` | Single NVMe disk with the `ID RawValues(6) Attribute Name` table (no Cur/Wor/Thr columns), Host Reads/Writes, and `SMART_NVME` hex dump. |
| `unknowns.txt` | Zero vs. missing semantics: disk 1 explicitly reports 0 °C / 0 hours / 0 GB; disk 2 omits them, has placeholder Firmware/Interface, a masked serial and no `Model` line (name falls back to the header). |
| `russian_cp1251.txt` | Russian labels and health words (`Хорошо`, `Тревога!`), encoded as Windows-1251 with CRLF. Contains two disks (Good + Warning). |

`russian_cp1251.txt` is intentionally **not UTF-8**: edit it through a
Windows-1251 conversion step, otherwise the fixture stops testing the ANSI
fallback. Tests also derive UTF-8-BOM and UTF-16-BOM variants of it in memory.

## Where the format comes from

Research was done on 2026-12-24 against the upstream project:

- [`DiskInfoDlgCopy.cpp` — `CDiskInfoDlg::SaveText`](https://github.com/hiyohiyo/CrystalDiskInfo/blob/master/DiskInfoDlgCopy.cpp)
  is the authoritative writer for Edit > Copy, `/Copy` and `/CopyExit`
  (`DiskInfo.txt`). It defines the rule-bounded `(NN) MODEL` headers, field
  labels, the `-- S.M.A.R.T. ---` table shapes (SATA 6/7/8-byte raw variants,
  NVMe, SandForce, JMicron, Indilinx), and the `IDENTIFY_DEVICE` /
  `SMART_*` dump sections that are not attributes. At the time of research it
  hardcodes English field labels in the copied text and writes UTF-8 without a
  BOM.
- [`Language/Russian.lang`](https://github.com/hiyohiyo/CrystalDiskInfo/blob/master/Language/Russian.lang)
  supplies the localised values: `[DiskStatus] GOOD=Хорошо`,
  `CAUTION=Тревога!`, `BAD=Плохо`, `UNKNOWN=Неизвестно`, and the Dialog labels
  used for the Russian aliases.
- [CrystalDiskInfo Advanced Features](https://crystalmark.info/en/software/crystaldiskinfo/crystaldiskinfo-advanced-features/)
  documents `/Copy` and `/CopyExit` as "Output 'Edit > Copy' result to
  DiskInfo.txt".
- A public [CrystalDiskInfo 9.9.2 copy sample](https://pastebin.com/jJkS9EzV)
  was used to cross-check the current layout (both SATA and NVMe tables).
  Nothing from it was copied into these fixtures.

Consequences, kept honest in the package documentation:

- English field labels are what current upstream emits; Russian **label**
  aliases are accepted defensively (translations/forks) and this fixture tests
  them, but they are not a promise that upstream prints them.
- Localised health words and units do appear in upstream output because
  `GetDiskStatus` and the power units are localised at runtime.
- The format has no stable public schema. Fixtures pin the behaviour we
  support, not a guarantee from CrystalDiskInfo. Re-check the upstream writer
  before relying on a new release's format.

## Mapping to tests

- `TestParseTwoDisksFixture` — `two_disks.txt`
- `TestParseNVMeFixture` — `nvme.txt`
- `TestParseUnknownsFixture` — `unknowns.txt`
- `TestRussianEncodingVariants` — `russian_cp1251.txt` plus in-memory UTF-8-BOM / UTF-16-BOM variants
- `TestLineEndingBOMAndSpacingVariants` — `two_disks.txt` reshaped to CRLF, CR, BOM, blank lines, trailing spaces and surrounding noise
- `TestFallbackWithoutDiskHeaders`, `TestAttributeVendorFormats`, `TestToleratesMalformedLines` — inline documents
- `TestParseErrors`, `TestSizeLimit`, `TestParseFile`, `TestParseHealth`, `TestParseTemperature` — inline cases
