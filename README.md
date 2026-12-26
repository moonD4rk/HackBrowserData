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

[![Release](https://img.shields.io/github/v/release/moonD4rk/HackBrowserData)](https://github.com/moonD4rk/HackBrowserData/releases/latest) [![Homebrew](https://img.shields.io/homebrew/v/hack-browser-data?color=blue)](https://formulae.brew.sh/formula/hack-browser-data) [![Stars](https://img.shields.io/github/stars/moonD4rk/HackBrowserData?style=flat&label=stars&color=blue)](https://github.com/moonD4rk/HackBrowserData) [![Downloads](https://img.shields.io/github/downloads/moonD4rk/HackBrowserData/total)](https://github.com/moonD4rk/HackBrowserData/releases) [![Tests](https://img.shields.io/github/actions/workflow/status/moonD4rk/HackBrowserData/test.yml?branch=main&label=tests)](https://github.com/moonD4rk/HackBrowserData/actions/workflows/test.yml) [![Coverage](https://img.shields.io/codecov/c/github/moonD4rk/HackBrowserData)](https://codecov.io/gh/moonD4rk/HackBrowserData) [![License](https://img.shields.io/github/license/moonD4rk/HackBrowserData)](LICENSE)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://hackbrowserdata.org/img/readme/results-dark.svg">
    <img src="https://hackbrowserdata.org/img/readme/results.svg" width="900" alt="hack-browser-data dump turns the passwords that browsers keep encrypted on disk into plain text">
  </picture>
</p>

Most browsers lock saved passwords and cookies to one computer and one account. HackBrowserData unlocks them with one command: it finds every browser and profile, gets the keys, and writes the data out in plain text.

## Highlights

- **Works with the latest Chrome, Edge and Brave**: decrypts App-Bound Encryption, no admin rights needed
- **Finds everything by itself**: every browser and every profile, preview versions included
- **Works while the browser is open**: it reads a copy and leaves your profile untouched
- **One file, fully offline**: nothing to install, nothing sent anywhere, just double-click it
- **9 kinds of data**: passwords, cookies, credit cards, history, bookmarks, downloads, extensions and web storage
- **Opens in your tools**: JSON, CSV for Excel, or cookies to import with the Cookie-Editor extension
- **Decrypts on another computer, too**: collect on Windows, decrypt on a Mac

## Supported browsers

| Browser | Windows | macOS | Linux |
| :-- | :-: | :-: | :-: |
| <img src="https://hackbrowserdata.org/img/readme/icons/chrome.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Chrome (Stable, Beta, Dev, Canary) | ✅ | ✅ | ✅ |
| <img src="https://hackbrowserdata.org/img/readme/icons/edge.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Edge (Stable, Beta, Dev, Canary) | ✅ | ✅ | ✅ |
| <img src="https://hackbrowserdata.org/img/readme/icons/brave.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Brave (Stable, Beta, Nightly) | ✅ | ✅ | ✅ |
| <img src="https://hackbrowserdata.org/img/readme/icons/firefox.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Firefox &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/zen.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Zen | ✅ | ✅ | ✅ |
| <img src="https://hackbrowserdata.org/img/readme/icons/chromium.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Chromium &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/opera.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Opera &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/opera-gx.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Opera&nbsp;GX &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/vivaldi.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Vivaldi &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/yandex.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Yandex &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/coccoc.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;CocCoc | ✅ | ✅ | ✅ |
| <img src="https://hackbrowserdata.org/img/readme/icons/arc.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Arc &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/avast.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Avast Secure Browser | ✅ | ✅ |  |
| <img src="https://hackbrowserdata.org/img/readme/icons/safari.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Safari |  | ✅ |  |
| <img src="https://hackbrowserdata.org/img/readme/icons/duckduckgo.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;DuckDuckGo &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/dc.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;DC &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/vought.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Vought | ✅ |  |  |
| <img src="https://hackbrowserdata.org/img/readme/icons/qq.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;QQ &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/sogou.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;Sogou &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/360.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;360&nbsp;Speed &nbsp; <img src="https://hackbrowserdata.org/img/readme/icons/360x.svg" width="16" height="19" align="absmiddle" alt="">&nbsp;360&nbsp;Speed&nbsp;X | ✅ |  |  |

Firefox and Safari export everything except credit cards and sessionStorage. The [full list](https://hackbrowserdata.org/browsers/) shows what each browser exports and its name for `-b`.

## Install

Download the file for your system from the [latest release](https://github.com/moonD4rk/HackBrowserData/releases/latest) and unpack it. On macOS and Linux you can also use Homebrew:

```bash
brew install moond4rk/tap/hack-browser-data
```

Windows and macOS may block the downloaded program the first time. The [FAQ](https://hackbrowserdata.org/faq/#is-this-malware-why-does-antivirus-flag-it) explains why, and the [installation guide](https://hackbrowserdata.org/installation/) shows how to check and allow it.

Or build it yourself with Go 1.20 or later:

```bash
git clone https://github.com/moonD4rk/HackBrowserData
cd HackBrowserData

# For your own system
go build ./cmd/hack-browser-data/

# For Windows, with App-Bound Encryption (also needs Zig)
make build-windows
```

More in the [build guide](https://hackbrowserdata.org/installation/#build-from-source).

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

On macOS, Safari also needs [Full Disk Access](https://hackbrowserdata.org/browsers/safari/#grant-full-disk-access-first), and on macOS 26.4 and later its passwords need `sudo` too. Every command and flag is in the [CLI reference](https://hackbrowserdata.org/cli/).

## Documentation

- [Getting started](https://hackbrowserdata.org/getting-started/): from download to the first export
- [CLI reference](https://hackbrowserdata.org/cli/): every command and flag
- [Output formats](https://hackbrowserdata.org/output-formats/): the fields of each category
- [How it works](https://hackbrowserdata.org/how-it-works/): what happens during a run
- [Decrypt on another computer](https://hackbrowserdata.org/cross-host/): take the keys and the data along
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
