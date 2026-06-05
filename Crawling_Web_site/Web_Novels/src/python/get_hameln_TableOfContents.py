import json
import sys
import os
import re
import sqlite3
import argparse

from bs4 import BeautifulSoup
import requests

# ==========================================
# === 引数と管理形式の設定 ===
# ==========================================
parser = argparse.ArgumentParser(description="ハーメルンの目次を取得・更新します")
parser.add_argument("novel_id", type=str, help="取得する小説のID（例: 227072）")
parser.add_argument("--mode", type=str, choices=["sqlite", "csv"], default="sqlite", 
                    help="管理形式の指定 (デフォルト: sqlite)")
args = parser.parse_args()

# ==========================================
# === 環境変数の設定 ===
# ==========================================
novel_id = args.novel_id
MANAGEMENT_MODE = args.mode 
SITE_TYPE = "hameln"         # DB用のサイト識別子

# ファイルパスの定義
LIST_DIR = "../../novel_database/"
CSV_FILE_NAME = "hameln_all_novel_id.list"
DB_FILE_NAME = "all_novels_database_01.db"

CSV_FILE_PATH = os.path.join(LIST_DIR, CSV_FILE_NAME)
DB_FILE_PATH = os.path.join(LIST_DIR, DB_FILE_NAME)

base_url = "https://syosetu.org"
prefix = "hameln_"
load_url = f"{base_url}/novel/{novel_id}/"

# ハーメルンはUA制限が厳しめなため、一般的なブラウザを偽装。R-18確認クッキーも設定。
ua_headers = {
    "User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
}
cookies = {"over18": "off"} # R-18作品もスクレイピングする場合は "on" に変更

json_filename = f'../../html/hameln/json/{prefix}{novel_id}.json'
html_filename = f'../../html/hameln/{prefix}{novel_id}.html'
home_dir = os.environ.get('HOME', '')

# ==========================================
# === スクレイピング関数群（純粋関数） ===
# ==========================================

def get_novel_base_info(soup_data):
    """
    タイトルと作者名を取得する（ハーメルン特化）
    削除されている場合などは "エラー" を返す
    """
    # タイトルの取得（<title>から抽出）
    title_tag = soup_data.find("title")
    if title_tag and "エラー" not in title_tag.text:
        # ハーメルンのタイトルタグは "小説名 - ハーメルン" となるため、後ろを削る
        novel_title = title_tag.text.replace(" - ハーメルン", "").strip()
    else:
        novel_title = "エラー"

    # 作者名の取得（"作者：" に続くaタグを探す）
    author_tag = soup_data.find(lambda tag: tag.name == "a" and "user" in tag.get("href", ""))
    novel_auther = author_tag.text.strip() if author_tag else "エラー"

    # ハーメルンはシリーズ名という概念が弱いため、空欄またはタイトルを代用
    novel_series_name = "N/A"

    return [novel_series_name, novel_title, novel_auther]

def get_page_counts(soup_data):
    """
    ハーメルンは基本的に目次が1ページに全て表示されるため、1を返す。
    （※もしページネーション対応が必要になった場合のために枠組みを残す）
    """
    return 1

def get_all_pages(page_num, novel_series_name, novel_title, novel_auther, target_novel_id, target_base_url, headers, req_cookies):
    """
    目次のエピソード一覧を取得してJSON構造にする
    """
    ep_num = 1
    chp_num = 1
    contents_json = {"__typename": "Story", "id": target_novel_id, "series": novel_series_name, "title": novel_title, "AuthorName": novel_auther}

    chapter_json_name = "Chapters_1"
    ep_list = []
    chapter_json = {"__typename": "Chapter", "chp_num": "", "ChapterName": "", "Episode": ep_list}

    # ハーメルンは1ページ完結が多いのでループは1回が基本
    for get_page_num in range(1, page_num + 1):
        _load_url = f"{target_base_url}/novel/{target_novel_id}/"
        l_html = requests.get(_load_url, headers=headers, cookies=req_cookies)
        l_soup = BeautifulSoup(l_html.content, "html.parser")
        
        # 目次テーブルの取得
        table = l_soup.find("table", {"width": "100%"})
        if not table:
            continue
            
        rows = table.find_all("tr")

        for row in rows:
            # 章のタイトル（colspanまたはbgcolorが含まれることが多い）
            chapter_tag = row.find("strong")
            link_tag = row.find("a")

            if chapter_tag and not link_tag:
                key_cp_title = chapter_tag.text.strip()
                chapter_json_name = f'Chapters_{chp_num}'
                ep_list = []
                chapter_json = {"__typename": "Chapter", "chp_num": chp_num,
                                "ChapterName": key_cp_title, "Episode": ep_list}
                chp_num += 1

            elif link_tag and 'href' in link_tag.attrs:
                # エピソードのリンク
                href = link_tag['href']
                if "./" in href or re.match(r'^\d+\.html', href):
                    td_list = row.find_all("td")
                    if len(td_list) >= 2:
                        novel_sub_title = link_tag.text.strip()
                        # URLの整形 (./1.html -> https://syosetu.org/novel/ID/1.html)
                        novel_sub_url = f"{target_base_url}/novel/{target_novel_id}/{href.replace('./', '')}"
                        
                        # 更新日の取得 (2つ目のtdセル)
                        novel_sub_update = td_list[1].text.strip().replace("\n", "")
                        
                        ep_list.append({"__typename": "Episode", "ep_num": ep_num, "url": novel_sub_url,
                                        "title": novel_sub_title, "publishedAt": novel_sub_update})
                        chapter_json["Episode"] = ep_list
                        contents_json[chapter_json_name] = chapter_json
                        ep_num += 1

    return contents_json

def create_html_file(list_dict, f_html, author_link_url):
    html_head = f"""
    <!DOCTYPE html>
    <html lang=ja>
    <html><head><title>{list_dict['title']}(id:{list_dict['id']})</title></head>
    <body>
    <h1>目次</h1>
    """.strip()

    html_footer = """
    </body>
    </html>
    """

    print(html_head, file=f_html)
    print(f"<h2> {list_dict['title']} (id: {list_dict['id']}) </h2>", file=f_html)
    print(f"<h2> by <a href=\"{author_link_url}\">{list_dict['AuthorName']}</a> </h2>", file=f_html)

    for chap_list_key in list_dict:
        if "Chapters_" in chap_list_key:
            ep_arry = list_dict[chap_list_key]
            # 章のタイトルがない場合は出力しない
            if ep_arry['ChapterName']:
                print(f"<h3>Chapter: {ep_arry['chp_num']} {ep_arry['ChapterName']}</h3>", file=f_html)
            
            print('<ul>', file=f_html) 
            for ep_info in ep_arry['Episode']:
                print(f"<li>Episode:{ep_info['ep_num']} <a href=\"{ep_info['url']}\">{ep_info['title']}</a> /{ep_info['publishedAt']}</li>", file=f_html)
            print('</ul>', file=f_html)
            
    print(html_footer, file=f_html)

# ==========================================
# === データベース / CSV 管理用関数群 ===
# ==========================================

def manage_with_sqlite(db_path, target_novel_id, site_type, title, latest_date, author_name="", series_name="", is_deleted=False):
    is_updated = True
    db_dir = os.path.dirname(db_path)
    if db_dir and not os.path.exists(db_dir):
        os.makedirs(db_dir, exist_ok=True)

    conn = sqlite3.connect(db_path)
    cursor = conn.cursor()


    cursor.execute('''
        CREATE TABLE IF NOT EXISTS novels (
            novel_id TEXT PRIMARY KEY,
            site_type TEXT,
            flag INTEGER, title TEXT,
            last_update TEXT,
            author_name TEXT,
            series_name TEXT
        )
    ''')

    if is_deleted:
        print(f"!!! [SQLITE] コンテンツ不在を検知。ID: {target_novel_id} の取得フラグを 0 (停止) に更新します。")
        cursor.execute('UPDATE novels SET flag = 0 WHERE novel_id = ?', (target_novel_id,))
        is_updated = False
    else:
        cursor.execute('SELECT last_update, flag FROM novels WHERE novel_id = ?', (target_novel_id,))
        row = cursor.fetchone()
        if row:
            db_last_update = row[0]
            if latest_date and db_last_update == latest_date:
                is_updated = False
                # ★追加: 更新がなくても、今回追加したカラム(作者・シリーズ)の空欄を自動で埋める
                cursor.execute('UPDATE novels SET author_name = ?, series_name = ? WHERE novel_id = ?', 
                               (author_name, series_name, target_novel_id))
            else:
                cursor.execute('UPDATE novels SET title = ?, last_update = ?, flag = 1, author_name = ?, series_name = ? WHERE novel_id = ?', 
                               (title, latest_date, author_name, series_name, target_novel_id))
        else:
            cursor.execute('INSERT INTO novels (novel_id, site_type, flag, title, last_update, author_name, series_name) VALUES (?, ?, ?, ?, ?, ?, ?)',
                           (target_novel_id, site_type, 1, title, latest_date, author_name, series_name))

    conn.commit()
    conn.close()
    return is_updated


def manage_with_csv(list_path, target_novel_id, latest_date, is_deleted=False):
    is_updated = True
    if not os.path.exists(list_path):
        print(f"警告: リストファイルが見つかりません ({list_path})")
        return False

    with open(list_path, "r", encoding="utf-8") as f:
        lines = f.readlines()
            
    new_lines = []
    found = False
    for line in lines:
        if line.startswith(f"{target_novel_id},"):
            found = True
            parts = line.split(',', 2)
            if is_deleted:
                print(f"!!! [CSV] コンテンツ不在を検知。ID: {target_novel_id} の取得フラグを 0 に更新します。")
                new_line = f"{parts[0]}, 0, {parts[2]}" if len(parts) >= 3 else line
                new_lines.append(new_line)
                is_updated = False
            else:
                if len(parts) == 3:
                    if latest_date and (latest_date in parts[2]):
                        is_updated = False
                        new_lines.append(line)
                    else:
                        sub_parts = parts[2].rsplit(',', 1)
                        if len(sub_parts) == 2 and (re.search(r'\d{4}/\d{2}/\d{2}', sub_parts[1]) or re.search(r'\d{4}年\d{2}月\d{2}日', sub_parts[1])):
                            new_line = f"{parts[0]},{parts[1]},{sub_parts[0]}, {latest_date}\n"
                        else:
                            clean_title = parts[2].rstrip('\n')
                            new_line = f"{parts[0]},{parts[1]},{clean_title}, {latest_date}\n"
                        new_lines.append(new_line)
                else:
                    new_lines.append(line)
        else:
            new_lines.append(line)
                
    if found or is_deleted:
        os.makedirs(os.path.dirname(list_path), exist_ok=True)
        with open(list_path, "w", encoding="utf-8") as f:
            f.writelines(new_lines)
            
    return is_updated

# ==========================================
# === メイン処理 ===
# ==========================================

def main():
    print("--------------------------------")
    
    # URLへのアクセスとデータ取得
    html = requests.get(load_url, headers=ua_headers, cookies=cookies)
    soup = BeautifulSoup(html.content, "html.parser")
    
    page_num = get_page_counts(soup)
    print("All Page Count : ", page_num)

    base_info = get_novel_base_info(soup)
    novel_series_name = base_info[0]
    novel_title = base_info[1]
    novel_auther = base_info[2]

    # ★ コンテンツ削除のチェック
    if novel_title is None or novel_title == "" or "エラー" in novel_title:
        print(f"\n################################################")
        print(f"警告: ハーメルンID {novel_id} のタイトルが取得できません。")
        print(f"削除または非公開の可能性があります。フラグを停止に更新します。")
        print(f"################################################")

        if MANAGEMENT_MODE == "sqlite":
            manage_with_sqlite(DB_FILE_PATH, novel_id, SITE_TYPE, None, None, is_deleted=True)
        elif MANAGEMENT_MODE == "csv":
            manage_with_csv(CSV_FILE_PATH, novel_id, None, is_deleted=True)
        
        sys.exit(0) # 以降のスクレイピング・ファイル出力を中断
    
    print("タイトル:", novel_title)
    print("シリーズ名:", novel_series_name)
    print("作者:", novel_auther)
    print("#################")

    # 目次リストの取得(JSON)
    list_dict = get_all_pages(page_num, novel_series_name, novel_title, novel_auther, novel_id, base_url, ua_headers, cookies)

    # 取得したデータから最新の更新日時を抽出
    latest_date = ""
    for chap_key in list_dict:
        if chap_key.startswith("Chapters_"):
            ep_arry = list_dict[chap_key]
            if ep_arry.get("Episode"):
                latest_date = ep_arry["Episode"][-1]["publishedAt"]

    # 設定されたモードに応じて、DBまたはCSVの更新関数を呼び出す
    if MANAGEMENT_MODE == "sqlite":
        print(f"[SQLiteモードで実行中] DB: {DB_FILE_NAME}")
        is_updated = manage_with_sqlite(DB_FILE_PATH, novel_id, SITE_TYPE, novel_title, latest_date, novel_auther, novel_series_name)
    elif MANAGEMENT_MODE == "csv":
        print(f"[CSVモードで実行中] List: {CSV_FILE_NAME}")
        is_updated = manage_with_csv(CSV_FILE_PATH, novel_id, latest_date)
    else:
        print("エラー: MANAGEMENT_MODE の設定が不正です。")
        sys.exit(1)

    # 更新有無に応じたHTML/JSONの出力
    if is_updated:
        print(f"【更新あり】コンテンツに更新が検出されました (最終更新: {latest_date})。HTMLとJSONを出力します。")

        os.makedirs(os.path.dirname(json_filename), exist_ok=True)
        os.makedirs(os.path.dirname(html_filename), exist_ok=True)
        
        with open(json_filename, 'w', encoding='utf-8') as f:
            print(json.dumps(list_dict, indent=4, ensure_ascii=False), file=f)

        with open(html_filename, 'w', encoding='utf-8') as f_html:
            create_html_file(list_dict, f_html, load_url)
    else:
        print(f"【更新なし】コンテンツに変更はありませんでした (最終更新: {latest_date})。出力処理をスキップします。")

if __name__ == "__main__":
    main()
