## db_tools 利用例一覧

## 1. 現在のDBの中身を一覧確認
```
pipenv run python -m tools.db_tool list
```

## 2. SQLite の内容を CSV (data/lists/*.list) へバックアップ書き出し
```
pipenv run python -m tools.db_tool export

```
## 3. CSV で編集した内容を SQLite へ反映
```
pipenv run python -m tools.db_tool import
```

## 4. 新しい作品をDBへ仮登録（次の run_batch で自動取得される）
```
pipenv run python -m tools.db_tool add narou n2732lu
```

## 5. 読み終わった・更新停止した作品の取得フラグを OFF (0) に切り替え
```
pipenv run python -m tools.db_tool toggle n2732lu
```
