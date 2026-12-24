# Internal maintainer records

These pages are extraction history for people maintaining `eshu-cli`. They
are not user documentation and nothing in the public docs tree links here.
If you want to install or use the CLI, start at
[Getting started](../getting-started/README.md).

| Path | What it is |
| --- | --- |
| [PROVENANCE.md](PROVENANCE.md) | Source commits and verbatim-file record for the day-one contract seed (`eshu-hq/eshu#8874`) |
| [pins/tier1-pin.md](pins/tier1-pin.md), [pins/tier2-pin.md](pins/tier2-pin.md), [pins/tier3-pin.md](pins/tier3-pin.md) | Per-file sha256 pins for the moved-package freeze, one file per tier |
| [pins/install-pin.md](pins/install-pin.md) | Pin and parity notes for the destination-authored `install nornicdb` command |

## Who reads these

`scripts/check-nofork.sh` reads the three `tier*-pin.md` files by path
(`PIN_FILES`), so keep them in `pins/` or update the script in the same
change. `scripts/check-parity.sh` hashes `docs/contract/PARITY.sha256`,
which stays in the public `docs/contract/` folder.
