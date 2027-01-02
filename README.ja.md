# ☁ Kumo Control

**すでに持っているサーバーを、ひとつの画面から管理するセルフホスト型コントロールパネル。**

Kumo Control は既存の Linux サーバーに SSH で接続し、メトリクスや Docker を Web 画面で管理します。
エージェントのインストールも、Docker の TCP ポートの公開も必要ありません。

[English](README.md) · [Español](README.es.md) · [アーキテクチャ](docs/architecture.md) ·
[セキュリティ](docs/security.md) · [API](docs/openapi.yaml) · [変更履歴](CHANGELOG.md)
(リンク先の文書は英語です)

> **v0.2.0-alpha.38: 開発プレビュー版です。本番環境での利用は保証していません。**
> サーバー・PostgreSQL・画面のロジックは自動テストで確認し、Docker Compose によるインストールは
> 変更のたびに GitHub 上で実行しています。実サーバーでの確認範囲は一部です。
> 詳しくは[検証状況](docs/verification.md)をご覧ください。

> この日本語は AI による翻訳で、ネイティブによる確認はまだ行っていません。修正の提案を歓迎します。

![デモの概要画面 (サーバーはシミュレーション)](docs/img/overview-ja.png)

## 主な機能

- **サーバー:** ED25519 のホスト指紋を固定した SSH 接続 (エージェント不要)。リアルタイムのメトリクスと履歴、
  Discord と Telegram へのアラート、サービス、定期タスク、Linux ユーザーと鍵、ufw・iptables・Oracle Cloud の
  ファイアウォール、ターミナル、ファイル。
- **Docker:** プロジェクト・コンテナ・イメージ・ボリューム・ネットワーク。Compose ファイルは適用前に変更内容を表示し、
  以前のバージョンにも戻せます。60 種類のアプリケーションのカタログ、データごと別のサーバーへ移す機能もあります。
- **デプロイ:** 公開・非公開の Git リポジトリ、ウェブフック、自動更新、ヘルスチェックと以前のバージョンへの復帰、
  本番に反映できるテスト用コピー。
- **ドメイン:** Caddy・nginx・Kumo 専用プロキシによる HTTPS 公開、Cloudflare DNS、証明書。
- **データ:** PostgreSQL・MySQL・MariaDB・Redis とフォルダーの毎日の暗号化バックアップ、2 つ目の保存先
  (フォルダーまたは S3)、毎週の復元テスト、データベースとユーザーの作成。
- **費用:** 出典付きのサーバー・ドメイン比較 (購入機能はありません) と、契約の更新期限の管理。
- **パネル:** サーバーごとの権限を持つ複数ユーザー、二要素認証、監査ログ、英語・スペイン語・日本語、
  ライトとダーク、スマートフォン対応、サーバーに接続しないデモ。
- **Kumo 自体:** 手元のコンピューターでもサーバーでも動き、自分のデータベースをバックアップし、署名付きのバージョンで更新します。

**未対応:** メールでのアラート、Google や GitHub でのログイン、Cloudflare 以外の DNS、パスフレーズ付きの SSH 鍵、
rootless Docker。今後の予定は[ロードマップ](docs/roadmap.md)をご覧ください。

## クイックスタート

必要なもの: Git、Compose v2 を含む Docker Engine または Docker Desktop、Python 3、インターネット接続。

```bash
git clone https://github.com/Duw0ng/kumo-control.git
cd kumo-control
python3 scripts/init_env.py
docker compose up -d --build
docker compose logs -f kumo
```

**http://localhost:8080** を開き (このホスト名のまま使ってください)、`.env` の `KUMO_ADMIN_PASSWORD` で
ログインします。「**デモを試す**」を選べば、サーバーなしでも画面を確認できます。デモのデータはブラウザーの
メモリにだけ存在し、実際のサーバーには何も送りません。

公開されるのは **127.0.0.1:8080 だけ**です。平文の HTTP をインターネットに公開しないでください。

## Windows (Docker なし)

リリースから `Kumo-Control-windows.zip` をダウンロードして専用のフォルダーに展開し、`local/Iniciar Kumo.bat` を
実行します。[Node.js](https://nodejs.org) が必要で、初回だけポータブル版の PostgreSQL をダウンロードします。
パスワードは、自動で作られる `.env` にあります。

## 安全に使うために

- まず、重要でないサーバーと専用の SSH 鍵で試してください。
- Docker を操作できる権限は、通常の環境では実質的に root 権限と同じです。画面の「読み取り専用」は Kumo の操作を
  止めますが、SSH 鍵そのものの権限は減りません。
- マスターキー (`KUMO_MASTER_KEY`) を失うと、保存した認証情報とバックアップは復号できません。別の場所に保管してください。

実サーバーの登録手順、運用、開発環境については[英語版 README](README.md) をご覧ください。

ライセンス: Apache-2.0。メンテナー: Duw0ng。
