# # Novels (Go Edition) — 高速Web小説クローラー＆目次ジェネレーター

Web小説サイト（小説家になろう・カクヨム・ハーメルン）の目次情報・更新履歴を取得し、SQLite データベースでの更新管理、JSON データ保存、および `w3m` ブラウザ向けの階層型ブックマーク HTML・目次 HTML を生成するシングルバイナリ CLI ツールです。

従来の Python 版とデータベーススキーマ・JSON 構造（`Chapters_N` 形式）・`config.ini` の互換性を維持しつつ、Go 言語による高速起動・並行処理（goroutine）および中間ページスキップ最適化を実装しています。

---

## 主な特徴

- **シングルバイナリ動作**: Go でコンパイルされた単一の実行ファイル（`novels`）のみで動作し、外部ランタイムや仮想環境を必要としません。
- **高速バッチ処理**:
  - サイト単位（なろう・カクヨム）の並行スクレイピング（goroutine）と同一サイト内の礼儀ウェイト制御を両立。
  - 小説家になろうの複数ページ作品では最終ページを先行チェックし、更新がない場合は中間ページの通信をスキップ。
- **既存資産との完全互換**:
  - SQLite データベース（`novels` テーブル）をそのまま引き継ぎ可能。
  - `w3m` で閲覧しやすいシンプルな静的 HTML 目次と階層型ブックマークを生成。

---

## ディレクトリ構成

```text
Novels-go/
├── cmd/
│   └── novels/
│       └── main.go              # CLI エントリーポイント・サブコマンド定義
├── internal/
│   ├── config/
│   │   └── config.go            # config.ini の読み込み・パス解決
│   ├── db/
│   │   └── sqlite.go            # SQLite 操作（一覧・追加・ON/OFF・状態同期）
│   ├── model/
│   │   └── novel.go             # 統一データモデル（Python版互換JSONマーシャリング）
│   ├── output/
│   │   ├── html.go              # 目次 HTML・JSON 保存・再レンダリング
│   │   └── bookmark.go          # w3m 用階層型ブックマーク HTML 生成
│   └── scraper/
│       ├── client.go            # 共通 HTTP クライアント（UA・Cookie・404検知）
│       ├── narou.go             # 小説家になろうスクレイパー（先行更新判定対応）
│       ├── kakuyomu.go          # カクヨムスクレイパー（__NEXT_DATA__ JSON解析）
│       ├── hameln.go            # ハーメルンスクレイパー
│       └── batch.go             # サイト並行バッチ実行オーケストレーター
├── config.ini                   # 設定ファイル（※環境に合わせて配置）
├── go.mod
├── go.sum
└── README.md

```

### `data/` および `output/` ディレクトリについて（事前の手動作成は不要）

`.gitignore` により `data/`・`output/`・`config.ini`・コンパイル済みバイナリ（`novels`）は Git 管理対象外となっていますが、**利用時に手動でディレクトリを作成する必要はありません。**

* **新規利用時**: `./novels` 実行時に `config.ini` で指定されたパスへ自動的にディレクトリ（`data/`, `output/json/<site>/`, `output/html/<site>/`）および SQLite テーブルが初期化・作成されます。
* **既存環境からの移行時**: 既存の `data/` および `output/` ディレクトリをそのまま配置（またはコピー）すれば、過去の更新履歴や蓄積済み JSON を引き継いで動作します。
* **バイナリ配布時**: 実行バイナリ `novels` と `config.ini` の 2 ファイルだけを任意のディレクトリに配置すれば、そのまま単体で動作します。

---

## セットアップ手順（ソース取得〜ビルド）

### 1. リポジトリの取得

```bash
git clone <リポジトリURL> Novels-go
cd Novels-go

```

### 2. 設定ファイル（`config.ini`）の準備

プロジェクトルートに `config.ini` を配置します（既存環境がある場合はそちらをコピーしてください）。

```ini
[Paths]
db_path = data/novels.db
output_dir = output
bookmark_path = output/bookmark.html

[UserAgents]
narou = Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36
kakuyomu = Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36
hameln = Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36

[Hameln]
over18 = off

```

### 3. ビルド

Go（1.21 以上推奨）がインストールされた環境で以下を実行し、シングルバイナリを生成します。

```bash
go mod tidy
go build -o novels ./cmd/novels

```

---

## 使い方（CLI コマンド一覧）

原則として `config.ini` が存在するディレクトリをカレントディレクトリにして `./novels` を実行します。

```text
使い方: novels <サブコマンド> [オプション]
  batch [--site narou|kakuyomu] [--force]  有効作品を一括取得しブックマーク更新
  scrape <site> <novel_id> [--force]       指定サイトの1作品を取得・更新
  db list [--site narou|kakuyomu|hameln]   登録作品の一覧を表示
  db add <site> <novel_id>                 新規作品をDBに登録 (ON状態)
  db enable <novel_id>                     指定作品の監視をONにする
  db disable <novel_id>                    指定作品の監視をOFFにする
  bookmark                                 w3m用ブックマークHTMLを生成
  render <site> <json_path>                保存済みJSONから目次HTMLを再生成

```

### よく使う操作例

#### 1. 登録作品の巡回・一括更新（日常運用）

DB 上で監視が有効（`FLAG = ON`）な作品を一括取得し、更新があった作品の JSON / HTML を保存したうえで `output/bookmark.html` を最新化します。

```bash
# 全有効作品を一括チェック（なろう・カクヨムを並行実行）
./novels batch

# 特定サイトのみ実行
./novels batch --site narou
./novels batch --site kakuyomu

# 更新日時の変化に関わらず全件HTML/JSONを再出力
./novels batch --force

```

*(※ ハーメルンは現在サイト側のボット対策の影響を受けるため、サイト無指定時の `batch` からは除外されています。個別実行する場合は `--site hameln` を明示してください)*

#### 2. 新規作品の追加と取得

```bash
# 1. DBに作品を登録（監視ON状態で登録）
./novels db add narou n9636x
./novels db add kakuyomu 2912051604658159287

# 2. 初回データ取得（または次の batch 実行時に自動取得）
./novels scrape narou n9636x

```

#### 3. 監視対象の一覧確認・ON/OFF 切り替え

```bash
# 登録作品の一覧表示
./novels db list
./novels db list --site kakuyomu

# 完結済み・巡回不要になった作品の監視をOFFにする
./novels db disable n9636x

# 監視を再開する
./novels db enable n9636x

```

#### 4. ブックマーク・目次 HTML の再生成（通信なし）

```bash
# 現在のDB状態から w3m 用ブックマークHTMLのみ再生成
./novels bookmark

# 保存済みの JSON ファイルから個別作品の目次HTMLを再生成
./novels render narou output/json/narou/narou_n9636x.json

```

