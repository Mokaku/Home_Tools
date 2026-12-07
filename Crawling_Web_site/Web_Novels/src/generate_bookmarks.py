import datetime
import re
import sqlite3

from src.config_loader import config


def parse_last_update(date_str, site_type):
    if not date_str:
        return None
    clean_date_str = date_str.strip()
    try:
        if site_type == "narou":
            match = re.search(r"\d{4}/\d{2}/\d{2} \d{2}:\d{2}", clean_date_str)
            if match:
                return datetime.datetime.strptime(match.group(), "%Y/%m/%d %H:%M")
        elif site_type == "kakuyomu":
            match = re.search(r"\d{4}年\d{2}月\d{2}日 \d{2}:\d{2}", clean_date_str)
            if match:
                return datetime.datetime.strptime(match.group(), "%Y年%m月%d日 %H:%M")
        elif site_type == "hameln":
            clean_date_str = re.sub(r"\(.*?\)", "", clean_date_str).strip()
            clean_date_str = clean_date_str.replace("(改)", "").replace("（改）", "").strip()
            match = re.search(r"\d{4}年\d{2}月\d{2}日 \d{2}:\d{2}", clean_date_str)
            if match:
                return datetime.datetime.strptime(match.group(), "%Y年%m月%d日 %H:%M")
    except ValueError:
        return None
    return None


def main():
    print("w3m用階層型ブックマークを生成しています...")

    if not config.db_path.exists():
        print(f"エラー: DBが見つかりません ({config.db_path})")
        return

    conn = sqlite3.connect(config.db_path)
    cursor = conn.cursor()
    novels_by_site = {"narou": {}, "kakuyomu": {}, "hameln": {}}

    try:
        cursor.execute(
            "SELECT novel_id, site_type, title, last_update, author_name, series_name FROM novels WHERE flag = 1"
        )
        rows = cursor.fetchall()
        now = datetime.datetime.now()

        for novel_id, site_type, title, last_update, author_name, series_name in rows:
            safe_author = author_name or "不明な作者"
            safe_series = series_name or "N/A"

            dt = parse_last_update(last_update, site_type)
            is_new = bool(dt and (now - dt).days <= config.new_mark_days)

            if site_type in novels_by_site:
                novels_by_site[site_type].setdefault(safe_author, {}).setdefault(
                    safe_series, []
                ).append({"id": novel_id, "title": title, "is_new": is_new})
    except sqlite3.OperationalError as e:
        print(f"DBエラー: {e}")
        return
    finally:
        conn.close()

    config.bookmark_path.parent.mkdir(parents=True, exist_ok=True)
    with config.bookmark_path.open("w", encoding="utf-8") as f:
        f.write(
            "<!DOCTYPE html>\n<html lang=ja>\n<head>\n<title>Web小説 ブックマーク</title>\n</head>\n<body>\n"
        )
        f.write("<h1>Web小説 更新リスト</h1>\n")

        site_labels = {"narou": "小説家になろう", "kakuyomu": "カクヨム", "hameln": "ハーメルン"}

        for site_key, site_label in site_labels.items():
            authors_dict = novels_by_site.get(site_key, {})
            if not authors_dict:
                continue

            f.write(f"<h2>{site_label}</h2>\n<ul>\n")
            for author, series_dict in sorted(authors_dict.items()):
                author_has_new = any(
                    novel["is_new"] for s_list in series_dict.values() for novel in s_list
                )
                a_prefix = "[更新] " if author_has_new else ""
                f.write(f"  <li><b>{a_prefix}{author}</b>\n    <ul>\n")

                for series, novels_list in sorted(series_dict.items()):
                    has_series = series and series not in {"N/A", "シリーズなし"}
                    series_has_new = any(novel["is_new"] for novel in novels_list)
                    s_prefix = "[更新] " if series_has_new else ""

                    if has_series:
                        f.write(f"      <li><i>【{s_prefix}{series}】</i>\n        <ul>\n")
                        indent = "          "
                    else:
                        indent = "      "

                    for novel in novels_list:
                        prefix = "[更新] " if novel["is_new"] else ""
                        html_path = (
                            config.output_html_dir / site_key / f"{site_key}_{novel['id']}.html"
                        )
                        f.write(
                            f'{indent}<li><a href="{html_path.as_uri()}">{prefix}{novel["title"]}</a></li>\n'
                        )

                    if has_series:
                        f.write("        </ul>\n      </li>\n")

                f.write("    </ul>\n  </li>\n")
            f.write("</ul>\n")
        f.write("</body>\n</html>\n")

    print(f"完了: {config.bookmark_path} に出力しました。")


if __name__ == "__main__":
    main()
