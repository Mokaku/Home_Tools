import sqlite3
import os
import datetime
import re

# ==========================================
# === 設定 ===
# ==========================================
DB_FILE_PATH = "../../novel_database/all_novels_database_01.db"
BOOKMARK_OUTPUT_PATH = "../../novel_database/bookmark.html"
NEW_MARK_DAYS = 3

# HTMLファイルのベースディレクトリ
HOME_DIR = os.environ.get('HOME', '')
BASE_HTML_DIR = f"{HOME_DIR}/Documents/Private/Novels/html"

def parse_last_update(date_str, site_type):
    """各サイトの更新日時文字列から、正確に日時データだけを抽出して変換する"""
    if not date_str:
        return None
    clean_date_str = date_str.strip()
    try:
        if site_type == "narou":
            # なろう特有の「（改）」などを無視し、日時部分のみを正確に抽出
            match = re.search(r'\d{4}/\d{2}/\d{2} \d{2}:\d{2}', clean_date_str)
            if match:
                return datetime.datetime.strptime(match.group(), "%Y/%m/%d %H:%M")
        elif site_type == "kakuyomu":
            match = re.search(r'\d{4}年\d{2}月\d{2}日 \d{2}:\d{2}', clean_date_str)
            if match:
                return datetime.datetime.strptime(match.group(), "%Y年%m月%d日 %H:%M")
        elif site_type == "hameln":
            clean_date_str = re.sub(r'\(.*?\)', '', clean_date_str).strip()
            clean_date_str = clean_date_str.replace('(改)', '').replace('（改）', '').strip()
            match = re.search(r'\d{4}年\d{2}月\d{2}日 \d{2}:\d{2}', clean_date_str)
            if match:
                return datetime.datetime.strptime(match.group(), "%Y年%m月%d日 %H:%M")
    except ValueError:
        return None
    return None

def main():
    print("w3m用階層型ブックマークを生成しています...")

    if not os.path.exists(DB_FILE_PATH):
        print(f"エラー: DBが見つかりません ({DB_FILE_PATH})")
        return

    conn = sqlite3.connect(DB_FILE_PATH)
    cursor = conn.cursor()

    # 構造: novels_by_site[site][author][series] = [novel1, novel2, ...]
    novels_by_site = {"narou": {}, "kakuyomu": {}, "hameln": {}}

    try:
        cursor.execute('SELECT novel_id, site_type, title, last_update, author_name, series_name FROM novels WHERE flag = 1')
        rows = cursor.fetchall()

        now = datetime.datetime.now()

        for row in rows:
            novel_id, site_type, title, last_update, author_name, series_name = row

            author_name = author_name if author_name else "不明な作者"
            series_name = series_name if series_name else "N/A"

            dt = parse_last_update(last_update, site_type)
            is_new = False
            if dt and (now - dt).days <= NEW_MARK_DAYS:
                is_new = True

            if site_type in novels_by_site:
                if author_name not in novels_by_site[site_type]:
                    novels_by_site[site_type][author_name] = {}
                if series_name not in novels_by_site[site_type][author_name]:
                    novels_by_site[site_type][author_name][series_name] = []

                novels_by_site[site_type][author_name][series_name].append({
                    "id": novel_id,
                    "title": title,
                    "is_new": is_new
                })

    except sqlite3.OperationalError as e:
        print(f"DBエラー: {e}")
        return
    finally:
        conn.close()

    # ==========================================
    # HTML書き出し処理
    # ==========================================
    os.makedirs(os.path.dirname(BOOKMARK_OUTPUT_PATH), exist_ok=True)
    with open(BOOKMARK_OUTPUT_PATH, 'w', encoding='utf-8') as f:
        f.write("<!DOCTYPE html>\n<html lang=ja>\n<head>\n<title>Web小説 ブックマーク</title>\n</head>\n<body>\n")
        f.write("<h1>Web小説 更新リスト</h1>\n")

        site_labels = {"narou": "小説家になろう", "kakuyomu": "カクヨム", "hameln": "ハーメルン"}

        for site_key, site_label in site_labels.items():
            authors_dict = novels_by_site.get(site_key, {})
            if not authors_dict:
                continue

            f.write(f"<h2>{site_label}</h2>\n")
            f.write("<ul>\n")

            # 1階層目: 作者名でループ
            for author, series_dict in sorted(authors_dict.items()):
                # ★追加機能: 作者配下に「更新あり」が1つでもあれば作者名にもマークをつける
                author_has_new = any(novel["is_new"] for s_list in series_dict.values() for novel in s_list)
                a_prefix = "[更新] " if author_has_new else ""
                
                f.write(f"  <li><b>{a_prefix}{author}</b>\n")
                f.write("    <ul>\n")

                # 2階層目: シリーズ名でループ
                for series, novels_list in sorted(series_dict.items()):
                    has_series = series and series != "N/A" and series != "シリーズなし"
                    
                    # ★追加機能: シリーズ配下に「更新あり」が1つでもあればシリーズ名にもマークをつける
                    series_has_new = any(novel["is_new"] for novel in novels_list)
                    s_prefix = "[更新] " if series_has_new else ""

                    if has_series:
                        f.write(f"      <li><i>【{s_prefix}{series}】</i>\n")
                        f.write("        <ul>\n")
                        indent = "          "
                    else:
                        indent = "      "

                    # 3階層目: 小説のタイトル（リンク）を出力
                    for novel in novels_list:
                        prefix = "[更新] " if novel["is_new"] else ""
                        
                        if site_key == "kakuyomu":
                            file_url = f"file://{BASE_HTML_DIR}/kakuyomu_{novel['id']}.html"
                        else:
                            file_url = f"file://{BASE_HTML_DIR}/{site_key}/{site_key}_{novel['id']}.html"

                        f.write(f'{indent}<li><a href="{file_url}">{prefix}{novel["title"]}</a></li>\n')

                    if has_series:
                        f.write("        </ul>\n")
                        f.write("      </li>\n")

                f.write("    </ul>\n")
                f.write("  </li>\n")

            f.write("</ul>\n")

        f.write("</body>\n</html>\n")

    print(f"完了: {BOOKMARK_OUTPUT_PATH} に出力しました。")

if __name__ == "__main__":
    main()
