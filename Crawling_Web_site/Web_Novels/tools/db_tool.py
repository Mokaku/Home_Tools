import argparse
import csv
import re
import sqlite3

from src.config_loader import config
from src.db_manager import init_db

CSV_HEADERS = [
    "novel_id",
    "site_type",
    "flag",
    "title",
    "last_update",
    "author_name",
    "series_name",
]


def get_connection() -> sqlite3.Connection:
    config.db_path.parent.mkdir(parents=True, exist_ok=True)
    conn = sqlite3.connect(config.db_path)
    init_db(conn.cursor())
    return conn


def cmd_list(args: argparse.Namespace) -> None:
    """DB内の登録作品一覧を表示する"""
    conn = get_connection()
    cursor = conn.cursor()

    query = "SELECT novel_id, site_type, flag, title, last_update, author_name FROM novels"
    params: list[str] = []
    if args.site:
        query += " WHERE site_type = ?"
        params.append(args.site)
    query += " ORDER BY site_type, flag DESC, novel_id"

    cursor.execute(query, params)
    rows = cursor.fetchall()
    conn.close()

    if not rows:
        print("登録されているデータがありません。")
        return

    print(f"{'SITE':<10} | {'ID':<22} | {'FLAG':<4} | {'LAST_UPDATE':<20} | {'TITLE'}")
    print("-" * 95)
    for novel_id, site_type, flag, title, last_update, _author in rows:
        status = "ON " if flag == 1 else "OFF"
        upd = last_update or "-"
        disp_title = (title or "(未取得)")[:35]
        print(f"{site_type:<10} | {novel_id:<22} | {status:<4} | {upd:<20} | {disp_title}")
    print(f"\n合計: {len(rows)} 件")


def cmd_export_csv(_args: argparse.Namespace) -> None:
    """SQLiteの内容をサイト別のCSVファイルへ書き出す (SQLite -> CSV)"""
    conn = get_connection()
    cursor = conn.cursor()
    cursor.execute(
        "SELECT novel_id, site_type, flag, title, last_update, author_name, series_name "
        "FROM novels ORDER BY site_type, novel_id"
    )
    rows = cursor.fetchall()
    conn.close()

    by_site: dict[str, list[tuple]] = {}
    for row in rows:
        site = row[1]
        by_site.setdefault(site, []).append(row)

    for site_type, csv_path in config.list_files.items():
        site_rows = by_site.get(site_type, [])
        csv_path.parent.mkdir(parents=True, exist_ok=True)

        with csv_path.open("w", encoding="utf-8", newline="") as f:
            writer = csv.writer(f)
            writer.writerow(CSV_HEADERS)
            for row in site_rows:
                writer.writerow(row)

        print(f"[EXPORT] {site_type}: {len(site_rows)} 件 -> {csv_path}")


def _parse_legacy_line(line: str, site_type: str) -> tuple | None:
    """旧フォーマット ([ID], [flag], [title], [last_update]) との後方互換パース"""
    parts = [p.strip() for p in line.split(",", 2)]
    if len(parts) < 3:
        return None

    novel_id = parts[0]
    try:
        flag = int(parts[1])
    except ValueError:
        flag = 1

    rest = parts[2]
    title = rest
    last_update = ""

    sub_parts = rest.rsplit(",", 1)
    if len(sub_parts) == 2:
        date_cand = sub_parts[1].strip()
        if re.search(r"\d{4}/\d{2}/\d{2}", date_cand) or re.search(
            r"\d{4}年\d{2}月\d{2}日", date_cand
        ):
            title = sub_parts[0].strip()
            last_update = date_cand

    return (novel_id, site_type, flag, title, last_update, "", "")


def cmd_import_csv(_args: argparse.Namespace) -> None:
    """CSVファイルを読み込みSQLiteへ反映する (CSV -> SQLite)"""
    conn = get_connection()
    cursor = conn.cursor()
    total = 0

    for site_type, csv_path in config.list_files.items():
        if not csv_path.exists():
            print(f"[SKIP] ファイルが見つかりません: {csv_path}")
            continue

        count = 0
        with csv_path.open("r", encoding="utf-8", newline="") as f:
            first_line = f.readline().strip()
            f.seek(0)

            # 新フォーマット（ヘッダー行あり）か旧フォーマットかを自動判別
            if first_line.startswith("novel_id,"):
                reader = csv.DictReader(f)
                for row in reader:
                    novel_id = row["novel_id"].strip()
                    if not novel_id:
                        continue
                    record = (
                        novel_id,
                        row.get("site_type") or site_type,
                        int(row.get("flag", 1)),
                        row.get("title", ""),
                        row.get("last_update", ""),
                        row.get("author_name", ""),
                        row.get("series_name", ""),
                    )
                    cursor.execute(
                        "INSERT OR REPLACE INTO novels "
                        "(novel_id, site_type, flag, title, last_update, author_name, series_name) "
                        "VALUES (?, ?, ?, ?, ?, ?, ?)",
                        record,
                    )
                    count += 1
            else:
                for raw_line in f:
                    line = raw_line.strip()
                    if not line:
                        continue
                    parsed = _parse_legacy_line(line, site_type)
                    if parsed:
                        cursor.execute(
                            "INSERT OR REPLACE INTO novels "
                            "(novel_id, site_type, flag, title, last_update, author_name, series_name) "
                            "VALUES (?, ?, ?, ?, ?, ?, ?)",
                            parsed,
                        )
                        count += 1

        print(f"[IMPORT] {site_type}: {count} 件をDBに反映しました ({csv_path.name})")
        total += count

    conn.commit()
    conn.close()
    print(f"完了: 合計 {total} 件を処理しました。")


def cmd_add(args: argparse.Namespace) -> None:
    """新しい作品IDをDBに仮登録する（次回バッチで詳細自動取得）"""
    conn = get_connection()
    cursor = conn.cursor()
    cursor.execute(
        "INSERT OR REPLACE INTO novels (novel_id, site_type, flag, title, last_update, author_name, series_name) "
        "VALUES (?, ?, 1, ?, '', '', '')",
        (args.novel_id, args.site, args.title or f"新規登録({args.novel_id})"),
    )
    conn.commit()
    conn.close()
    print(f"登録完了: [{args.site}] {args.novel_id} (flag=1)")


def cmd_toggle(args: argparse.Namespace) -> None:
    """指定IDの取得フラグ (1:有効 / 0:停止) を切り替える"""
    conn = get_connection()
    cursor = conn.cursor()
    cursor.execute("SELECT flag, title FROM novels WHERE novel_id = ?", (args.novel_id,))
    row = cursor.fetchone()

    if not row:
        print(f"エラー: ID '{args.novel_id}' はDBに見つかりません。")
        conn.close()
        return

    new_flag = 0 if row[0] == 1 else 1
    cursor.execute("UPDATE novels SET flag = ? WHERE novel_id = ?", (new_flag, args.novel_id))
    conn.commit()
    conn.close()
    status_str = "1 (有効)" if new_flag == 1 else "0 (停止)"
    print(f"更新完了: {row[1]} ({args.novel_id}) -> flag = {status_str}")


def main() -> None:
    parser = argparse.ArgumentParser(description="Novels DB ⇔ CSV 管理・編集ツール")
    subparsers = parser.add_subparsers(dest="command", required=True)

    # list
    p_list = subparsers.add_parser("list", help="DB内の作品一覧を表示")
    p_list.add_argument("--site", choices=["narou", "kakuyomu", "hameln"], help="サイトで絞り込み")
    p_list.set_defaults(func=cmd_list)

    # export
    p_export = subparsers.add_parser("export", help="SQLite -> CSV へ全件書き出し")
    p_export.set_defaults(func=cmd_export_csv)

    # import
    p_import = subparsers.add_parser("import", help="CSV -> SQLite へ全件インポート")
    p_import.set_defaults(func=cmd_import_csv)

    # add
    p_add = subparsers.add_parser("add", help="新規作品IDをDBに登録")
    p_add.add_argument("site", choices=["narou", "kakuyomu", "hameln"], help="サイト種別")
    p_add.add_argument("novel_id", help="作品ID")
    p_add.add_argument("--title", default="", help="仮タイトル（省略可）")
    p_add.set_defaults(func=cmd_add)

    # toggle
    p_toggle = subparsers.add_parser("toggle", help="取得フラグの ON/OFF を切り替え")
    p_toggle.add_argument("novel_id", help="対象の作品ID")
    p_toggle.set_defaults(func=cmd_toggle)

    args = parser.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
