import argparse
import datetime
import json
import sys

import requests
from bs4 import BeautifulSoup

from src.config_loader import config
from src.db_manager import sync_novel_status
from src.output_manager import save_outputs

SITE_TYPE = "kakuyomu"
BASE_URL = "https://kakuyomu.jp"
USER_PAGE_URL = "https://kakuyomu.jp/users"


class KakuyomuParser:
    def __init__(self, work_id: str, apollo_state: dict):
        self.__work_id = work_id
        self.__rec = apollo_state
        self.__work_key = f"Work:{self.__work_id}"
        self.__author_ref = self.__rec.get(self.__work_key, {}).get("author", {}).get("__ref")

    def get_work_title(self):
        return self.__rec.get(self.__work_key, {}).get("title")

    def get_author_activity_name(self):
        return self.__rec.get(self.__author_ref, {}).get("activityName", "不明な作者")

    def get_author_screen_name(self):
        return self.__rec.get(self.__author_ref, {}).get("name", "")

    def get_last_update(self):
        last_ep_at = self.__rec.get(self.__work_key, {}).get("lastEpisodePublishedAt")
        if last_ep_at:
            return datetime.datetime.fromisoformat(last_ep_at).strftime("%Y年%m月%d日 %H:%M")
        return ""

    def _build_episode_item(self, ep_key: str, ep_num: int) -> dict:
        ep_data = self.__rec[ep_key]
        iso_date = ep_data["publishedAt"]
        pub_date = datetime.datetime.fromisoformat(iso_date).strftime("%Y年%m月%d日 %H:%M")
        return {
            "__typename": "Episode",
            "ep_num": ep_num,
            "url": f"{BASE_URL}/works/{self.__work_id}/episodes/{ep_data['id']}",
            "title": ep_data["title"],
            "publishedAt": pub_date,
        }

    def build_contents_json(self) -> dict:
        contents_json = {
            "__typename": "Story",
            "id": self.__work_id,
            "series": "N/A",
            "title": self.get_work_title(),
            "AuthorName": self.get_author_activity_name(),
            "AuthorUrl": f"{USER_PAGE_URL}/{self.get_author_screen_name()}",
            "LastUpdate": self.get_last_update(),
        }

        ep_num = 1
        chp_num = 1
        toc_refs = self.__rec.get(self.__work_key, {}).get("tableOfContents", [])

        if toc_refs:
            for toc_ref_obj in toc_refs:
                toc_data = self.__rec.get(toc_ref_obj["__ref"], {})
                chapter_ref = toc_data.get("chapter")
                chapter_title = (
                    self.__rec[chapter_ref["__ref"]].get("title", "")
                    if chapter_ref and chapter_ref.get("__ref") in self.__rec
                    else ""
                )

                ep_list = []
                for ep_ref_obj in toc_data.get("episodeUnions", []):
                    ep_key = ep_ref_obj["__ref"]
                    if ep_key in self.__rec:
                        ep_list.append(self._build_episode_item(ep_key, ep_num))
                        ep_num += 1

                if ep_list:
                    contents_json[f"Chapters_{chp_num}"] = {
                        "__typename": "Chapter",
                        "chp_num": chp_num if chapter_title else "",
                        "ChapterName": chapter_title,
                        "Episode": ep_list,
                    }
                    chp_num += 1
        else:
            ep_list = [
                self._build_episode_item(key, idx + 1)
                for idx, key in enumerate(k for k in self.__rec if k.startswith("Episode:"))
            ]
            contents_json["Chapters_1"] = {
                "__typename": "Chapter",
                "chp_num": "",
                "ChapterName": "",
                "Episode": ep_list,
            }

        return contents_json


def fetch_contents_json(novel_id: str, headers: dict) -> dict | None:
    load_url = f"{BASE_URL}/works/{novel_id}"
    html = requests.get(load_url, headers=headers)
    soup = BeautifulSoup(html.content, "html.parser")

    next_data_tag = soup.find(id="__NEXT_DATA__")
    if not next_data_tag:
        return None

    print("\n..... Data Load OK")
    j = json.loads(next_data_tag.text)
    apollo_state = j["props"]["pageProps"]["__APOLLO_STATE__"]

    parser_obj = KakuyomuParser(novel_id, apollo_state)
    title = parser_obj.get_work_title()
    if not title or title == "None":
        return None

    list_dict = parser_obj.build_contents_json()
    print("--------------------------------")
    print("タイトル:", list_dict["title"])
    print("作者:", list_dict["AuthorName"])
    print("#################")
    return list_dict


def main():
    parser = argparse.ArgumentParser(description="カクヨム!の目次を取得・更新します")
    parser.add_argument("novel_id", type=str, help="取得する小説のID")
    parser.add_argument("--mode", type=str, choices=["sqlite", "csv"], default=config.default_mode)
    parser.add_argument(
        "--force", action="store_true", help="更新がなくてもHTML/JSONを強制出力する"
    )
    args = parser.parse_args()

    headers = {"User-Agent": config.user_agents[SITE_TYPE]}
    list_dict = fetch_contents_json(args.novel_id, headers)

    if list_dict is None:
        print(
            f"\n警告: カクヨムID {args.novel_id} のデータが取得できません。フラグを停止に更新します。"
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
        series_name="N/A",
    )

    if is_updated or args.force:
        print(f"【出力実行】HTMLとJSONを出力します (最終更新: {list_dict['LastUpdate']})。")
        save_outputs(SITE_TYPE, args.novel_id, list_dict, f"{BASE_URL}/works/{args.novel_id}")
    else:
        print(
            f"【更新なし】コンテンツに変更はありませんでした (最終更新: {list_dict['LastUpdate']})。出力処理をスキップします。"
        )


if __name__ == "__main__":
    main()
