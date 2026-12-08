import json

from src.config_loader import config


def render_toc_html(list_dict: dict, f_html, fallback_author_url: str):
    """全サイト共通の中間JSON構造から目次HTMLを書き出す"""
    author_link_url = list_dict.get("AuthorUrl", fallback_author_url)
    last_update = list_dict.get("LastUpdate", "")

    html_head = f"""<!DOCTYPE html>
<html lang="ja">
<head><meta charset="utf-8"><title>{list_dict["title"]}(id:{list_dict["id"]})</title></head>
<body>
<h1>目次</h1>"""

    print(html_head, file=f_html)
    print(f"<h2> {list_dict['title']} (id: {list_dict['id']}) </h2>", file=f_html)
    print(f'<h2> by <a href="{author_link_url}">{list_dict["AuthorName"]}</a>', file=f_html)
    if last_update:
        print(f" ( 最終更新日：{last_update} ) </h2>", file=f_html)
    else:
        print("</h2>", file=f_html)

    for chap_list_key, ep_arry in list_dict.items():
        if chap_list_key.startswith("Chapters_"):
            if ep_arry.get("ChapterName"):
                chp_prefix = f"Chapter: {ep_arry['chp_num']} " if ep_arry.get("chp_num") else ""
                print(f"<h3>{chp_prefix}{ep_arry['ChapterName']}</h3>", file=f_html)

            print("<ul>", file=f_html)
            for ep_info in ep_arry["Episode"]:
                print(
                    f'<li>Episode:{ep_info["ep_num"]} <a href="{ep_info["url"]}">{ep_info["title"]}</a> /{ep_info["publishedAt"]}</li>',
                    file=f_html,
                )
            print("</ul>", file=f_html)

    print("</body>\n</html>", file=f_html)


def save_outputs(site_type: str, novel_id: str, list_dict: dict, fallback_author_url: str):
    """JSONとHTMLの両方を所定のディレクトリへ保存する"""
    prefix = f"{site_type}_"
    json_path = config.output_json_dir / site_type / f"{prefix}{novel_id}.json"
    html_path = config.output_html_dir / site_type / f"{prefix}{novel_id}.html"

    json_path.parent.mkdir(parents=True, exist_ok=True)
    html_path.parent.mkdir(parents=True, exist_ok=True)

    with json_path.open("w", encoding="utf-8") as f_json:
        json.dump(list_dict, f_json, indent=4, ensure_ascii=False)

    with html_path.open("w", encoding="utf-8") as f_html:
        render_toc_html(list_dict, f_html, fallback_author_url)
