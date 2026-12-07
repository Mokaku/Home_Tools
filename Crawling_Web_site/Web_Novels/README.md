# Novels スクレイピング・目次管理システム 運用マニュアル

プロジェクトルート（`/Users/mmiotproject/Documents/Private/Novels`）に移動してから、すべてのコマンドを実行します。

```bash
cd /Users/mmiotproject/Documents/Private/Novels

```

---

## 1. 日常の定常操作（一括更新〜閲覧）

### ① 全作品の一括更新＆ブックマーク再生成（cron登録用）

DBに登録されている有効な作品（`flag = 1`）をすべて巡回し、更新があった作品のHTML・JSONを出力したあと、`output/bookmark.html` を自動再生成します。

```bash
# 標準実行（SQLiteモード）
pipenv run python -m src.run_batch

# CSVリストをマスターとして一括実行する場合
pipenv run python -m src.run_batch --mode csv

```

### ② w3m での閲覧

生成されたブックマークファイルを開きます。

```bash
w3m output/bookmark.html

```

---

## 2. 新しい作品の登録〜初回取得フロー

新しい小説を追跡リストに追加したいときは、「① 登録」→「② 取得」の2ステップで行います。

### パターンA：個別スクレイパーで直接登録＆取得する（おすすめ・最短）

個別スクリプトを実行すると、DBへの新規登録（`flag = 1`）と目次HTML/JSONの初回生成が1回で完了します。

```bash
# 小説家になろう (例: n2732lu)
pipenv run python -m src.scrapers.narou n2732lu

# カクヨム (例: 16818093085917789154)
pipenv run python -m src.scrapers.kakuyomu 16818093085917789154

# ハーメルン (例: 227072)
pipenv run python -m src.scrapers.hameln 227072

```

※ 登録後にブックマーク一覧へ反映させるには、以下を実行します（次回の `run_batch` 時にも自動反映されます）。

```bash
pipenv run python -m src.generate_bookmarks

```

### パターンB：DBツールでIDだけ仮登録しておき、次回バッチでまとめて取得する

複数の作品をあとで一括取得したい場合に便利です。

```bash
# 1. IDをDBに仮登録（サイト名: narou / kakuyomu / hameln）
pipenv run python -m tools.db_tools add narou n2732lu

# 2. 一括バッチを実行して詳細・目次を取得
pipenv run python -m src.run_batch

```

---

## 3. データベース・リスト管理（`tools.db_tools`）

SQLite DB（`data/novels.db`）の参照・状態変更・CSVとの双方向変換を行います。

| やりたいこと | 実行コマンド |
| --- | --- |
| **登録作品の一覧表示** | `pipenv run python -m tools.db_tools list` |
| **サイト別に絞り込んで一覧表示** | `pipenv run python -m tools.db_tools list --site kakuyomu` |
| **取得の有効/停止（ON/OFF）切替** | `pipenv run python -m tools.db_tools toggle <novel_id>` |
| **SQLite → CSV へバックアップ書き出し** | `pipenv run python -m tools.db_tools export` |
| **CSV → SQLite へ一括インポート** | `pipenv run python -m tools.db_tools import` |

---

## 4. トラブルシューティング・特殊オプション

* **更新日時が変わっていなくてもHTML/JSONを強制再出力したい**
個別スクリプトに `--force` オプションをつけて実行します。
```bash
pipenv run python -m src.scrapers.kakuyomu 16818093085917789154 --force

```


* **ブックマークHTMLだけを手動で再生成したい**
DBの内容から `output/bookmark.html` だけを即座に作り直します（Webアクセスなし）。
```bash
pipenv run python -m src.generate_bookmarks

```


* **設定を変更したい（保存先パス、新着マーク日数、R-18設定など）**
ルート直下の `config.ini` を編集してください（Pythonコードの書き換えは不要です）。

---

## 5. 開発・メンテナンス用コマンド（Git / Ruff）

コードを編集したあとは、コミット前に Ruff でチェックと整形を行います。

```bash
# 静的解析（Lint）と自動修正
pipenv run ruff check --fix src/ tools/

# コードフォーマットの統一
pipenv run ruff format src/ tools/

```

---

## 6. ディレクトリ構成早見表

```text
Novels/
├── config.ini              # 全体設定ファイル（パス、UA、モード等）
├── pyproject.toml          # Ruff（Linter/Formatter）設定
├── README.md               # 本ドキュメント
├── src/                    # プログラム本体
│   ├── run_batch.py        # 一括バッチ実行
│   ├── generate_bookmarks.py # w3mブックマーク生成
│   └── scrapers/           # サイト別スクレイパー（narou / kakuyomu / hameln）
├── tools/
│   └── db_tools.py         # DB一覧・ON/OFF切替・CSV双方向変換ツール
├── data/
│   ├── novels.db           # 本番SQLiteデータベース
│   └── lists/              # CSVモード用・エクスポート用リストファイル
└── output/                 # 自動生成物（再生成可能）
    ├── bookmark.html       # w3m用ブックマーク
    ├── html/{site}/        # 閲覧用目次HTML
    └── json/{site}/        # 共通フォーマットの中間JSON

```

---

### クイックリファレンス（よく使う5コマンド）

普段の運用で使うコマンドは実質この5つに集約されています。

1. **一括更新**: `pipenv run python -m src.run_batch`
2. **新規追加**: `pipenv run python -m src.scrapers.<サイト名> <novel_id>`
3. **一覧確認**: `pipenv run python -m tools.db_tools list`
4. **監視停止/再開**: `pipenv run python -m tools.db_tools toggle <novel_id>`
5. **閲覧**: `w3m output/bookmark.html`

