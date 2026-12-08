import argparse
import sqlite3
import subprocess
import sys

from src.config_loader import BASE_DIR, config

SCRAPER_MODULES = {
    "narou": "src.scrapers.narou",
    "kakuyomu": "src.scrapers.kakuyomu",
    "hameln": "src.scrapers.hameln",
}


def get_targets_from_sqlite():
    if not config.db_path.exists():
        print(f"エラー: データベースファイルが見つかりません ({config.db_path})")
        return []

    conn = sqlite3.connect(config.db_path)
    cursor = conn.cursor()
    try:
        cursor.execute("SELECT novel_id, site_type, title FROM novels WHERE flag = 1")
        return cursor.fetchall()
    except sqlite3.OperationalError:
        print("エラー: テーブルが存在しません。")
        return []
    finally:
        conn.close()


def get_targets_from_csv():
    targets = []
    for site_type, csv_path in config.list_files.items():
        if not csv_path.exists():
            print(f"警告: リストファイルが見つかりません ({csv_path})")
            continue

        with csv_path.open(encoding="utf-8") as f:
            for raw_line in f:
                line = raw_line.strip()
                if not line:
                    continue
                parts = line.split(",", 2)
                if len(parts) >= 3:
                    novel_id, flag, title = parts[0].strip(), parts[1].strip(), parts[2].strip()
                    if flag == "1":
                        targets.append((novel_id, site_type, title))
                    else:
                        print(f"PASS: [{site_type}] {title}")
    return targets


def main():
    parser = argparse.ArgumentParser(description="統合一括スクレイピングバッチ")
    parser.add_argument("--mode", choices=["sqlite", "csv"], default=config.default_mode)
    args = parser.parse_args()

    print(f"=== 統合一括取得バッチ開始 (モード: {args.mode}) ===")
    targets = get_targets_from_sqlite() if args.mode == "sqlite" else get_targets_from_csv()

    if not targets:
        print("実行対象のコンテンツがありませんでした。")
        sys.exit(0)

    for novel_id, site_type, title in targets:
        print("\n==========================================")
        print(f"処理開始: [{site_type}] {title} (ID: {novel_id})")
        print("==========================================")

        target_module = SCRAPER_MODULES.get(site_type)
        if not target_module:
            print(f"エラー: 対応するモジュールが未定義です ({site_type})")
            continue

        subprocess.run(
            [sys.executable, "-m", target_module, novel_id, "--mode", args.mode],
            check=False,
            cwd=BASE_DIR,
        )

    print("\n=== 統合一括取得バッチ完了 ===")
    print("\n=== ブックマークの再生成 ===")
    subprocess.run([sys.executable, "-m", "src.generate_bookmarks"], check=False, cwd=BASE_DIR)


if __name__ == "__main__":
    main()
