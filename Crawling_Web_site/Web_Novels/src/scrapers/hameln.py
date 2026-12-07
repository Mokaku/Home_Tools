import argparse
import re
import sys

import requests
from bs4 import BeautifulSoup

from src.config_loader import config
from src.db_manager import sync_novel_status
from src.output_manager import save_outputs

SITE_TYPE = "hameln"
BASE_URL = "https://syosetu.org"


def get_novel_base_info(soup_data):
    title_tag = soup_data.find("title")
    if title_tag and "エラー" not in title_tag.text:
        novel_title = title_tag.text.replace(" - ハーメルン", "").strip()
    else:
        novel_title = "エラー"

    author_tag = soup_data.find(lambda tag: tag.name == "a" and "user" in tag.get("href", ""))
    novel_author = author_tag.text.strip() if author_tag else "エラー"
    return "N/A", novel_title, novel_author


def fetch_contents_json(novel_id: str, headers: dict, cookies: dict) -> dict | None:
    load_url = f"{BASE_URL}/novel/{novel_id}/"
    html = requests.get(load_url, headers=headers, cookies=cookies)
    soup = BeautifulSoup(html.content, "html.parser")

    series_name, title, author = get_novel_base_info(soup)
    if not title or "エラー" in title:
        return None

    print("All Page Count :  1")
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

    table = soup.find("table", {"width": "100%"})
    if table:
        for row in table.find_all("tr"):
            chapter_tag = row.find("strong")
            link_tag = row.find("a")

            if chapter_tag and not link_tag:
                key_cp_title = chapter_tag.text.strip()
                chapter_json_name = f"Chapters_{chp_num}"
                ep_list = []
                chapter_json = {
                    "__typename": "Chapter",
                    "chp_num": chp_num,
                    "ChapterName": key_cp_title,
                    "Episode": ep_list,
                }
                chp_num += 1
            elif link_tag and "href" in link_tag.attrs:
                href = link_tag["href"]
                if "./" in href or re.match(r"^\d+\.html", href):
                    td_list = row.find_all("td")
                    if len(td_list) >= 2:
                        novel_sub_title = link_tag.text.strip()
                        novel_sub_url = f"{BASE_URL}/novel/{novel_id}/{href.replace('./', '')}"
                        novel_sub_update = td_list[1].text.strip().replace("\n", "")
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
    parser = argparse.ArgumentParser(description="ハーメルンの目次を取得・更新します")
    parser.add_argument("novel_id", type=str, help="取得する小説のID（例: 227072）")
    parser.add_argument("--mode", type=str, choices=["sqlite", "csv"], default=config.default_mode)
    parser.add_argument(
        "--force", action="store_true", help="更新がなくてもHTML/JSONを強制出力する"
    )
    args = parser.parse_args()

    print("--------------------------------")
    headers = {"User-Agent": config.user_agents[SITE_TYPE]}
    cookies = {"over18": config.hameln_over18}
    list_dict = fetch_contents_json(args.novel_id, headers, cookies)

    if list_dict is None:
        print(
            f"\n警告: ハーメルンID {args.novel_id} のタイトルが取得できません。フラグを停止に更新します。"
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
        save_outputs(SITE_TYPE, args.novel_id, list_dict, f"{BASE_URL}/novel/{args.novel_id}/")
    else:
        print(
            f"【更新なし】コンテンツに変更はありませんでした (最終更新: {list_dict['LastUpdate']})。出力処理をスキップします。"
        )


if __name__ == "__main__":
    main()
