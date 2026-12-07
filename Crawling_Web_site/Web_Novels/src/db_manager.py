import re
import sqlite3

from src.config_loader import config


def init_db(cursor):
    cursor.execute("""
        CREATE TABLE IF NOT EXISTS novels (
            novel_id TEXT PRIMARY KEY,
            site_type TEXT,
            flag INTEGER,
            title TEXT,
            last_update TEXT,
            author_name TEXT,
            series_name TEXT
        )
    """)


def update_record_sqlite(
    target_novel_id: str,
    site_type: str,
    title: str | None,
    latest_date: str | None,
    author_name: str = "",
    series_name: str = "",
    is_deleted: bool = False,
) -> bool:
    """SQLiteを用いて更新日時を管理し、更新の有無を返す"""
    is_updated = True
    db_path = config.db_path
    db_path.parent.mkdir(parents=True, exist_ok=True)

    conn = sqlite3.connect(db_path)
    cursor = conn.cursor()
    init_db(cursor)

    if is_deleted:
        print(
            f"!!! [SQLITE] コンテンツ不在を検知。ID: {target_novel_id} の取得フラグを 0 (停止) に更新します。"
        )
        cursor.execute("UPDATE novels SET flag = 0 WHERE novel_id = ?", (target_novel_id,))
        is_updated = False
    else:
        cursor.execute(
            "SELECT last_update, flag FROM novels WHERE novel_id = ?", (target_novel_id,)
        )
        row = cursor.fetchone()
        if row:
            db_last_update = row[0]
            if latest_date and db_last_update == latest_date:
                is_updated = False
                cursor.execute(
                    "UPDATE novels SET author_name = ?, series_name = ? WHERE novel_id = ?",
                    (author_name, series_name, target_novel_id),
                )
            else:
                cursor.execute(
                    "UPDATE novels SET title = ?, last_update = ?, flag = 1, author_name = ?, series_name = ? WHERE novel_id = ?",
                    (title, latest_date, author_name, series_name, target_novel_id),
                )
        else:
            cursor.execute(
                "INSERT INTO novels (novel_id, site_type, flag, title, last_update, author_name, series_name) VALUES (?, ?, ?, ?, ?, ?, ?)",
                (target_novel_id, site_type, 1, title, latest_date, author_name, series_name),
            )

    conn.commit()
    conn.close()
    return is_updated


def update_record_csv(
    target_novel_id: str, site_type: str, latest_date: str | None, is_deleted: bool = False
) -> bool:
    """CSV(.list)形式を用いて更新日時を管理し、更新の有無を返す"""
    list_path = config.list_files.get(site_type)
    if not list_path or not list_path.exists():
        print(f"警告: リストファイルが見つかりません ({list_path})")
        return False

    with list_path.open(encoding="utf-8") as f:
        lines = f.readlines()

    is_updated = True
    new_lines = []
    found = False

    for line in lines:
        if line.startswith(f"{target_novel_id},"):
            found = True
            parts = line.split(",", 2)
            if is_deleted:
                print(
                    f"!!! [CSV] コンテンツ不在を検知。ID: {target_novel_id} の取得フラグを 0 に更新します。"
                )
                new_line = f"{parts[0]}, 0, {parts[2]}" if len(parts) >= 3 else line
                new_lines.append(new_line)
                is_updated = False
            elif len(parts) == 3:
                if latest_date and (latest_date in parts[2]):
                    is_updated = False
                    new_lines.append(line)
                else:
                    sub_parts = parts[2].rsplit(",", 1)
                    if len(sub_parts) == 2 and (
                        re.search(r"\d{4}/\d{2}/\d{2}", sub_parts[1])
                        or re.search(r"\d{4}年\d{2}月\d{2}日", sub_parts[1])
                    ):
                        new_line = f"{parts[0]},{parts[1]},{sub_parts[0]}, {latest_date}\n"
                    else:
                        clean_title = parts[2].rstrip("\n")
                        new_line = f"{parts[0]},{parts[1]},{clean_title}, {latest_date}\n"
                    new_lines.append(new_line)
            else:
                new_lines.append(line)
        else:
            new_lines.append(line)

    if found or is_deleted:
        list_path.parent.mkdir(parents=True, exist_ok=True)
        with list_path.open("w", encoding="utf-8") as f:
            f.writelines(new_lines)

    return is_updated


def sync_novel_status(
    mode: str,
    target_novel_id: str,
    site_type: str,
    title: str | None = None,
    latest_date: str | None = None,
    author_name: str = "",
    series_name: str = "",
    is_deleted: bool = False,
) -> bool:
    """モード(sqlite/csv)に応じて更新処理を一元呼び出しするファサード関数"""
    if mode == "sqlite":
        print(f"[SQLiteモードで実行中] DB: {config.db_path.name}")
        return update_record_sqlite(
            target_novel_id, site_type, title, latest_date, author_name, series_name, is_deleted
        )
    elif mode == "csv":
        list_path = config.list_files.get(site_type)
        print(f"[CSVモードで実行中] List: {list_path.name if list_path else '未定義'}")
        return update_record_csv(target_novel_id, site_type, latest_date, is_deleted)
    else:
        raise ValueError(f"不正な管理モードです: {mode}")
