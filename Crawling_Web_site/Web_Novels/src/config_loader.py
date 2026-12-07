import configparser
from pathlib import Path

BASE_DIR = Path(__file__).resolve().parents[1]
CONFIG_PATH = BASE_DIR / "config.ini"


class AppConfig:
    def __init__(self, config_path: Path = CONFIG_PATH):
        self.parser = configparser.ConfigParser()
        if not config_path.exists():
            raise FileNotFoundError(f"設定ファイルが見つかりません: {config_path}")
        self.parser.read(config_path, encoding="utf-8")

        # [general]
        self.default_mode = self.parser.get("general", "default_mode", fallback="sqlite")
        self.new_mark_days = self.parser.getint("general", "new_mark_days", fallback=3)

        # [paths] (BASE_DIR基準の絶対Pathに解決)
        self.db_path = BASE_DIR / self.parser.get("paths", "db_path", fallback="data/novels.db")
        self.list_dir = BASE_DIR / self.parser.get("paths", "list_dir", fallback="data/lists")
        self.output_html_dir = BASE_DIR / self.parser.get(
            "paths", "output_html_dir", fallback="output/html"
        )
        self.output_json_dir = BASE_DIR / self.parser.get(
            "paths", "output_json_dir", fallback="output/json"
        )
        self.bookmark_path = BASE_DIR / self.parser.get(
            "paths", "bookmark_path", fallback="output/bookmark.html"
        )

        # [lists]
        self.list_files = {
            site: self.list_dir / filename for site, filename in self.parser.items("lists")
        }

        # [http]
        self.user_agents = {
            "narou": self.parser.get("http", "ua_narou"),
            "kakuyomu": self.parser.get("http", "ua_kakuyomu"),
            "hameln": self.parser.get("http", "ua_hameln"),
        }

        # [hameln]
        self.hameln_over18 = self.parser.get("hameln", "over18", fallback="off")


# シングルトン的にインポートして使えるインスタンス
config = AppConfig()
