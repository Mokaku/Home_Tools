import argparse
import sys

import requests
from bs4 import BeautifulSoup

from src.config_loader import config
from src.db_manager import sync_novel_status
from src.output_manager import save_outputs

SITE_TYPE = "narou"
BASE_URL = "https://ncode.syosetu.com"


def get_novel_base_info(soup_data):
    novel_series = soup_data.find(class_="p-novel__series")
    novel_series_name = "N/A" if novel_series is None else novel_series.text.strip()

    title_tag = soup_data.find(class_="p-novel__title")
    novel_title = title_tag.text.strip() if title_tag else "エラー"

    author_tag = soup_data.find(class_="p-novel__author")
    novel_author = author_tag.text.strip() if author_tag else "エラー"

    return novel_series_name, novel_title, novel_author


def get_page_counts(soup_data):
    novel_page_contents = soup_data.find("div", class_="c-pager")
    if novel_page_contents is None:
        return 1
    last_page_line = novel_page_contents.find("a", class_="c-pager__item c-pager__item--last")
    last_page_url = last_page_line["href"]
    return int(last_page_url.split("?")[1].split("=")[1])


def fetch_contents_json(novel_id: str, headers: dict) -> dict | None:
    load_url = f"{BASE_URL}/{novel_id}/"
    html = requests.get(load_url, headers=headers)
    soup = BeautifulSoup(html.content, "html.parser")

    series_name, title, author = get_novel_base_info(soup)
    if not title or "エラー" in title:
        return None

    page_num = get_page_counts(soup)
    print("All Page Count : ", page_num)
    print("タイトル:", title)
    print("シリーズ名:", series_name)
    print("作者:", author)
    print("#################")

    ep_num = 1
    chp_num = 1
    contents_json = {
        "__typename": "Story",
        "id": novel_id,
        "series": series_name,
        "title": title,
        "AuthorName": author,
        "AuthorUrl": load_url,
    }

    chapter_json_name = "Chapters_1"
    ep_list = []
    chapter_json = {"__typename": "Chapter", "chp_num": "", "ChapterName": "", "Episode": ep_list}

    for get_page_num in range(1, page_num + 1):
        _load_url = f"{BASE_URL}/{novel_id}/?p={get_page_num}"
        l_html = requests.get(_load_url, headers=headers)
        l_soup = BeautifulSoup(l_html.content, "html.parser")
        novel_main_contents = l_soup.find("div", class_="p-eplist")
        if not novel_main_contents:
            continue

        for key in novel_main_contents.find_all(
            class_=["p-eplist__chapter-title", "p-eplist__sublist"]
        ):
            if key.find(class_="p-eplist__subtitle") is None:
                key_cp_title = key.text.strip()
                chapter_json_name = f"Chapters_{chp_num}"
                ep_list = []
                chapter_json = {
                    "__typename": "Chapter",
                    "chp_num": chp_num,
                    "ChapterName": key_cp_title,
                    "Episode": ep_list,
                }
                chp_num += 1
            else:
                key_link = key.find(class_="p-eplist__subtitle")
                key_update_date = key.find(class_="p-eplist__update")
                novel_sub_url = f"{BASE_URL}{key_link.get('href')}"
                novel_sub_title = key_link.text.strip()
                novel_sub_update = key_update_date.text.strip().replace("\n", "")
                ep_list.append(
                    {
                        "__typename": "Episode",
                        "ep_num": ep_num,
                        "url": novel_sub_url,
                        "title": novel_sub_title,
                        "publishedAt": novel_sub_update,
                    }
                )
                chapter_json["Episode"] = ep_list
                contents_json[chapter_json_name] = chapter_json
                ep_num += 1

    latest_date = ""
    for chap_key, chap_data in contents_json.items():
        if chap_key.startswith("Chapters_") and chap_data.get("Episode"):
            latest_date = chap_data["Episode"][-1]["publishedAt"]
    contents_json["LastUpdate"] = latest_date

    return contents_json


def main():
    parser = argparse.ArgumentParser(description="なろう小説の目次を取得・更新します")
    parser.add_argument("novel_id", type=str, help="取得する小説のID（例: n2732lu）")
    parser.add_argument("--mode", type=str, choices=["sqlite", "csv"], default=config.default_mode)
    parser.add_argument(
        "--force", action="store_true", help="更新がなくてもHTML/JSONを強制出力する"
    )
    args = parser.parse_args()

    print("--------------------------------")
    headers = {"User-Agent": config.user_agents[SITE_TYPE]}
    list_dict = fetch_contents_json(args.novel_id, headers)

    if list_dict is None:
        print(
            f"\n警告: なろうID {args.novel_id} のタイトルが取得できません。フラグを停止に更新します。"
        )
        sync_novel_status(args.mode, args.novel_id, SITE_TYPE, is_deleted=True)
        sys.exit(0)

    is_updated = sync_novel_status(
        args.mode,
        args.novel_id,
        SITE_TYPE,
        title=list_dict["title"],
        latest_date=list_dict["LastUpdate"],
        author_name=list_dict["AuthorName"],
        series_name=list_dict["series"],
    )

    if is_updated or args.force:
        print(f"【出力実行】HTMLとJSONを出力します (最終更新: {list_dict['LastUpdate']})。")
        save_outputs(SITE_TYPE, args.novel_id, list_dict, f"{BASE_URL}/{args.novel_id}/")
    else:
        print(
            f"【更新なし】コンテンツに変更はありませんでした (最終更新: {list_dict['LastUpdate']})。出力処理をスキップします。"
        )


if __name__ == "__main__":
    main()
