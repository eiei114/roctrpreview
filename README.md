# RoCTR Preview

See your Roblox icon and thumbnail among real, current games before you publish them.

It is one program with no dependencies. It serves a page on your own machine that looks like a Roblox home, charts and search page, filled with the games Roblox lists right now, and puts your game among them.

[日本語](#日本語)

## Install

With [mise](https://mise.jdx.dev):

```bash
mise use -g github:eiei114/roctrpreview
roctrpreview open
```

To pin it for a project instead, add this to its `mise.toml`:

```toml
[tools]
"github:eiei114/roctrpreview" = "0.2.0"
```

Without mise, download the file for your system from [Releases](https://github.com/eiei114/roctrpreview/releases), or run `go install github.com/eiei114/roctrpreview@latest`.

## Use

Open the **Your game** panel at the top right and add your icon (512×512), thumbnail (1920×1080), name and numbers.

| Control | What it does |
|---|---|
| Shuffle | Draws other games at random. Charts draw from their own ~95 games, Home from all charts together. |
| Get latest | Fetches the line-up again and shows it in Roblox's order. |
| Pin these games | Keeps the games on screen, also after a reload, so you can compare thumbnails under the same conditions. |
| Your position: Random | A random place in every row. The button next to it moves you again. |
| Your position: Newest game's place | Where the most recently released game of each row sits. |
| Your position: First | The first card of every row. |

The pin is stored in the browser for the address you use, so it does not follow you to another port. Roblox may drop old image links, so pin again if pictures go missing.

## Commands

| Command | |
|---|---|
| `roctrpreview open` | Start if needed and open the browser |
| `roctrpreview start` | Start in the background |
| `roctrpreview status` | Show whether it is running, and its URL |
| `roctrpreview stop` | Stop it |
| `roctrpreview serve` | Run in the foreground |
| `roctrpreview doctor` | Check the data folder, the server and the Roblox connection |

`--port`, `--host` and `--json` work with each of them, and `ROCTRPREVIEW_PORT` and `ROCTRPREVIEW_HOST` change the defaults. The default is `http://127.0.0.1:8765/`. If that port is taken, `start` and `open` use the next free one.

## Data

Games, icons, thumbnails and release dates come from Roblox's public web APIs, without a login. The line-up is cached for five minutes, and images for six hours, in your user cache folder. If Roblox does not answer, the last saved games are shown and the panel says so. Your own images never leave the browser.

These APIs are not documented for this use and can change.

## 日本語

自分の Roblox ゲームのアイコンとサムネイルを、いま実際に並んでいるゲームの中に置いて見え方を確かめるツールです。

```bash
mise use -g github:eiei114/roctrpreview
roctrpreview open
```

右上の **Your game** から画像・名前・数字を入れます。

- **Shuffle**: まわりのゲームをランダムに入れ替える
- **Get latest**: 最新の並びを取り直す
- **Pin these games**: まわりのゲームを固定する（再読み込みしても同じ。サムネイルの比較用）
- **Your position**: 自分のゲームの位置。ランダム、各列でいちばん新しく公開されたゲームの位置、先頭から選ぶ

## License

MIT. This project is not affiliated with or endorsed by Roblox Corporation. Game names and images shown in the preview belong to their owners.
