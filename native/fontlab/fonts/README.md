# Font lab faces

These files are downloaded, not committed: they are tens of megabytes, and a
lab build is the only thing that reads them. `fetch.sh` puts them here.

| Family | Weights | Licence |
|---|---|---|
| LXGW Neo XiHei | 400 | SIL OFL 1.1 (open source, commercial use allowed) |
| Noto Sans SC | 400 / 500 / 700 | SIL OFL 1.1 |
| MiSans | 300 / 400 / 500 / 600 / 700 / 900 | Xiaomi font licence: free for commercial use, not open source |
| HarmonyOS Sans SC | 300 / 400 / 500 / 700 | Huawei font licence: free for commercial use, not open source |

The lab is a comparison harness for choosing the editor's face. The MiSans and
HarmonyOS files are here because their licences allow use in a product, not
redistribution as a font; they are never part of a shipped binary — only a
build made with `-tags fontlab` embeds them, and that build is a development
artifact.
