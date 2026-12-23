<div align="center">
<a href="https://hackbrowserdata.org">
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/brand/mark-dark.svg">
  <img src="assets/brand/mark.svg" alt="HackBrowserData logo" width="112" height="112">
</picture>
</a>

# HackBrowserData

**Decrypt and export passwords, cookies, history and more from 29 browsers on Windows, macOS and Linux.**

For authorized security testing, incident response and digital forensics.

[Website](https://hackbrowserdata.org) · [Documentation](https://hackbrowserdata.org/getting-started/) · [Download](https://github.com/moonD4rk/HackBrowserData/releases/latest)

[![Release](https://img.shields.io/github/v/release/moonD4rk/HackBrowserData)](https://github.com/moonD4rk/HackBrowserData/releases/latest) [![Downloads](https://img.shields.io/github/downloads/moonD4rk/HackBrowserData/total)](https://github.com/moonD4rk/HackBrowserData/releases) [![Tests](https://github.com/moonD4rk/HackBrowserData/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/moonD4rk/HackBrowserData/actions/workflows/test.yml) [![License](https://img.shields.io/github/license/moonD4rk/HackBrowserData)](LICENSE)

</div>

<p align="center">
  <img src="assets/readme/terminal.svg" width="900" alt="hack-browser-data dump -b chrome exports nine files, one per category, next to a sample of the JSON it writes">
</p>

## Features

- **Just double-click**: one file, nothing to install; it finds every browser and profile by itself
- **29 browsers**, preview versions included: Chrome, Edge, Brave, Opera, Vivaldi, Firefox, Safari and more
- **9 kinds of data**: passwords, cookies, history, bookmarks, downloads, credit cards, extensions and web storage
- **3 formats**: JSON, CSV, and cookies ready to import into the Cookie-Editor extension
- **Works while the browser is open**: it copies the files first and reads only the copies
- **Decrypts on another computer**: take the keys and the data along, then finish offline on any system
- **App-Bound Encryption**: the Windows x64 release also decrypts the cookies of Chrome 127 and later

## Install

Download the file for your system from the [latest release](https://github.com/moonD4rk/HackBrowserData/releases/latest) and unpack it. On macOS and Linux you can also use Homebrew:

```bash
brew install moond4rk/tap/hack-browser-data
```

Windows and macOS may block the downloaded program the first time. The [FAQ](https://hackbrowserdata.org/faq/#is-this-malware-why-does-antivirus-flag-it) explains why, and the [installation guide](https://hackbrowserdata.org/installation/) shows how to check and allow it.

## Quick start

**Double-click `hack-browser-data`.** It exports everything it finds to a `results` folder.

- **Windows and Linux**: it runs without a window, and `results` appears next to the program.
- **macOS**: Terminal opens and asks for your login password, and `results` is in your home folder.

**Or use a terminal**, with `dump`:

```bash
# Export everything to ./results
hack-browser-data dump

# Only some browsers and categories, as CSV
hack-browser-data dump -b chrome,edge -c password,cookie -f csv

# Show the browsers and profiles it finds
hack-browser-data list
```

On macOS, Safari also needs Full Disk Access. Every command and flag is in the [CLI reference](https://hackbrowserdata.org/cli/).

## Supported browsers

| Browser | Windows | macOS | Linux |
| :-- | :-: | :-: | :-: |
| Chrome (Stable, Beta, Dev, Canary) | ✅ | ✅ | ✅ |
| Edge (Stable, Beta, Dev, Canary) | ✅ | ✅ | ✅ |
| Brave (Stable, Beta, Nightly) | ✅ | ✅ | ✅ |
| Chromium, Opera, Opera GX, Vivaldi, Yandex, CocCoc | ✅ | ✅ | ✅ |
| Firefox, Zen | ✅ | ✅ | ✅ |
| Arc, Avast Secure Browser | ✅ | ✅ |  |
| QQ, 360 Speed, 360 Speed X, Sogou, DC, DuckDuckGo, Vought | ✅ |  |  |
| Safari |  | ✅ |  |

Firefox and Safari export everything except credit cards and sessionStorage. The [full list](https://hackbrowserdata.org/browsers/) shows the name to use with `-b`.

## Decrypt on another computer

A copied browser profile normally cannot be decrypted elsewhere. Take its keys along, and it can.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/cross-host-dark.svg">
    <img src="assets/readme/cross-host.svg" width="880" alt="dumpkeys and archive produce keys.json and browser-data.zip on one computer; restore decrypts them on another">
  </picture>
</p>

```bash
# On the computer with the data
hack-browser-data dumpkeys -o keys.json
hack-browser-data archive -o browser-data.zip

# On yours
hack-browser-data restore --keys keys.json --data-zip browser-data.zip
```

This works for all Chromium-based browsers. `keys.json` holds the keys in plain text, so treat it like a password. More in the [cross-host guide](https://hackbrowserdata.org/cross-host/).

## Documentation

- [Getting started](https://hackbrowserdata.org/getting-started/): from download to the first export
- [CLI reference](https://hackbrowserdata.org/cli/): every command and flag
- [Output formats](https://hackbrowserdata.org/output-formats/): the fields of each category
- [How it works](https://hackbrowserdata.org/how-it-works/): what happens during a run
- [FAQ](https://hackbrowserdata.org/faq/): empty results, keychain prompts, antivirus

## Responsible use

Use it only on systems and accounts that you own or are authorized to examine. You are responsible for how you use it; the authors accept no liability.

## Contributing

Bug reports and pull requests are welcome. Start with the [contribution guide](CONTRIBUTING.md).

<!-- readme: collaborators,contributors -start -->
<table>
	<tbody>
		<tr>
            <td align="center">
                <a href="https://github.com/moonD4rk">
                    <img src="https://avatars.githubusercontent.com/u/24284231?v=4" width="100;" alt="moonD4rk"/>
                    <br />
                    <sub><b>Roger</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/Aquilao">
                    <img src="https://avatars.githubusercontent.com/u/25531497?v=4" width="100;" alt="Aquilao"/>
                    <br />
                    <sub><b>Aquilao Official</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/uinfziuna8n">
                    <img src="https://avatars.githubusercontent.com/u/43719451?v=4" width="100;" alt="uinfziuna8n"/>
                    <br />
                    <sub><b>uinfziuna8n</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/slimwang">
                    <img src="https://avatars.githubusercontent.com/u/14370794?v=4" width="100;" alt="slimwang"/>
                    <br />
                    <sub><b>slimwang</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/stevenlele">
                    <img src="https://avatars.githubusercontent.com/u/15964380?v=4" width="100;" alt="stevenlele"/>
                    <br />
                    <sub><b>stevenlele</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/VMpc">
                    <img src="https://avatars.githubusercontent.com/u/50967051?v=4" width="100;" alt="VMpc"/>
                    <br />
                    <sub><b>Cyrus</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/camandel">
                    <img src="https://avatars.githubusercontent.com/u/5462153?v=4" width="100;" alt="camandel"/>
                    <br />
                    <sub><b>Carlo Mandelli</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/drogers0">
                    <img src="https://avatars.githubusercontent.com/u/120214987?v=4" width="100;" alt="drogers0"/>
                    <br />
                    <sub><b>David Rogers</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/ac0d3r">
                    <img src="https://avatars.githubusercontent.com/u/26270009?v=4" width="100;" alt="ac0d3r"/>
                    <br />
                    <sub><b>zznQ</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/slark-yuxj">
                    <img src="https://avatars.githubusercontent.com/u/95608083?v=4" width="100;" alt="slark-yuxj"/>
                    <br />
                    <sub><b>YuXJ</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/mybonesaremorepowerful92">
                    <img src="https://avatars.githubusercontent.com/u/308560070?v=4" width="100;" alt="mybonesaremorepowerful92"/>
                    <br />
                    <sub><b>mybonesaremorepowerful92</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/mirefly">
                    <img src="https://avatars.githubusercontent.com/u/4984681?v=4" width="100;" alt="mirefly"/>
                    <br />
                    <sub><b>mirefly</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/lc6464">
                    <img src="https://avatars.githubusercontent.com/u/64722907?v=4" width="100;" alt="lc6464"/>
                    <br />
                    <sub><b>LC</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/zhe6652">
                    <img src="https://avatars.githubusercontent.com/u/24725680?v=4" width="100;" alt="zhe6652"/>
                    <br />
                    <sub><b>zhe6652</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/testwill">
                    <img src="https://avatars.githubusercontent.com/u/8717479?v=4" width="100;" alt="testwill"/>
                    <br />
                    <sub><b>guoguangwu</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/freddy77">
                    <img src="https://avatars.githubusercontent.com/u/1009640?v=4" width="100;" alt="freddy77"/>
                    <br />
                    <sub><b>freddy77</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/BeichenDream">
                    <img src="https://avatars.githubusercontent.com/u/43266206?v=4" width="100;" alt="BeichenDream"/>
                    <br />
                    <sub><b>beichen</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/SantiiRepair">
                    <img src="https://avatars.githubusercontent.com/u/94815926?v=4" width="100;" alt="SantiiRepair"/>
                    <br />
                    <sub><b>Santiago Ramirez</b></sub>
                </a>
            </td>
		</tr>
		<tr>
            <td align="center">
                <a href="https://github.com/DUptain1993">
                    <img src="https://avatars.githubusercontent.com/u/220633839?v=4" width="100;" alt="DUptain1993"/>
                    <br />
                    <sub><b>Daniel Uptain </b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/dexhek">
                    <img src="https://avatars.githubusercontent.com/u/39654918?v=4" width="100;" alt="dexhek"/>
                    <br />
                    <sub><b>Ciprian Conache</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/a-urth">
                    <img src="https://avatars.githubusercontent.com/u/3456803?v=4" width="100;" alt="a-urth"/>
                    <br />
                    <sub><b>a-urth</b></sub>
                </a>
            </td>
            <td align="center">
                <a href="https://github.com/Amir-78">
                    <img src="https://avatars.githubusercontent.com/u/68391526?v=4" width="100;" alt="Amir-78"/>
                    <br />
                    <sub><b>Amir.</b></sub>
                </a>
            </td>
		</tr>
	<tbody>
</table>
<!-- readme: collaborators,contributors -end -->

## Acknowledgements

HackBrowserData is part of the 404Team [StarLink-Galaxy](https://github.com/knownsec/404StarLink2.0-Galaxy) program. JetBrains supports it with a free [open source license](https://www.jetbrains.com/?from=HackBrowserData).

## License

[MIT](LICENSE)
