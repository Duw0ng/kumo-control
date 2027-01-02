// Japanese texts of the errors, with the same codes as api-errors.ts.
export const ja: Record<string, string> = {
  session_expired: 'セッションの期限が切れました。もう一度ログインしてください。',
  invalid_credentials: 'ユーザー名またはパスワードが違います。',
  second_factor_required: '認証アプリのコードを入力してください。',
  invalid_code: 'コードが違うか、すでに使用済みです。次のコードを待ってください。',
  password_change_required: '先に自分のパスワードを決めてください。',
  weak_password:
    '12 文字以上で、現在のものと異なり、ユーザー名を含まないパスワードにしてください。',
  owner_password: '所有者のパスワードは .env ファイルで設定します。',
  totp_active: '二要素認証はすでにオンです。',
  totp_not_started: '最初からやり直してください。',
  session_not_found: 'そのセッションはすでに終了しています。',
  admin_only: '管理者だけが実行できます。',
  owner_only: '管理者を変更できるのは所有者だけです。',
  level_required: 'あなたのアカウントには、このサーバーでこの操作をする権限がありません。',
  user_name:
    '英小文字・数字・ドット・ハイフンで 2〜32 文字にしてください。予約済みの名前もあります。',
  user_exists: '同じ名前のユーザーがすでにいます。',
  user_not_found: 'そのユーザーまたはサーバーはもうありません。ページを更新してください。',
  user_limit: 'ユーザーが多すぎます。',
  login_rate_limited: 'このアドレスからの試行が多すぎます。',
  session_limit: 'セッションが多すぎます。先にログアウトしてください。',
  database_unavailable: 'データベースを利用できません。',
  terminal_disabled: 'このサーバーではターミナルが許可されていません。',
  terminal_limit: '開いているターミナルが多すぎます。',
  stream_limit: '開いているリアルタイム表示が多すぎます。',
  controller_inactive: '別の Kumo がこのデータベースを使っています。操作はブロックされています。',
  audit_unavailable: '監査ログを利用できないため、操作をブロックしました。',
  audit_outcome_unknown: '監査の結果を記録できませんでした。再試行する前に調べてください。',
  ssh_unreachable: 'SSH のホストまたはポートに接続できませんでした。',
  ssh_auth_failed: 'SSH 認証に失敗しました。アカウントと鍵を確認してください。',
  ssh_timeout: 'リモートの接続または操作が時間切れになりました。',
  ssh_identity_mismatch: 'SSH ホスト指紋が一致しません。別の手段で確認してください。',
  ssh_handshake_failed: 'SSH のハンドシェイクに失敗しました。',
  linux_required: '対応しているのは Linux サーバーだけです。',
  docker_permission_denied:
    'Docker へのアクセスが拒否されました。ソケットと SSH の権限を確認してください。',
  docker_unavailable: 'Docker ソケットを利用できません。',
  docker_not_found: 'Docker リソースが見つかりません。',
  docker_conflict: '競合のため、Docker が操作を拒否しました。',
  docker_rejected: 'Docker が操作を拒否しました。',
  remote_failed: 'リモート操作に失敗しました。再試行する前に調べてください。',
  origin_forbidden: 'このリクエスト元は許可されていません。',
  unsupported_media: '対応していない形式のリクエストです。',
  invalid_json: 'リクエストのデータが無効です。',
  invalid_request: '無効なリクエストです。',
  invalid_server_fields: 'サーバー名・ポート・SSH ユーザーを確認してください。',
  invalid_host: 'IP アドレスまたはホスト名だけを入力してください。',
  invalid_fingerprint: '有効な ED25519 SHA256 ホスト指紋を入力してください。',
  invalid_key: 'パスフレーズのない、有効な専用の SSH 鍵を入力してください。',
  remote_busy: 'リモートの読み取りが多すぎます。少し待ってから再試行してください。',
  worker_busy: '操作の処理が混み合っているか、停止中です。先にジョブを確認してください。',
  server_job_active: 'このサーバーではすでに操作を実行中です。',
  control_disabled: 'このサーバーではコンテナの操作が許可されていません。',
  confirmation_required: '明示的な確認が必要です。',
  invalid_action: '無効な、または確認されていないコンテナ操作です。',
  name_confirmation_required: 'コンテナ名を正確に入力してください。',
  protection_failed: 'コンテナの保護を読み取りまたは更新できませんでした。',
  plan_changed: 'プロジェクトが変わりました。計画をもう一度確認してください。',
  project_not_found: 'プロジェクトが見つかりません。',
  default_timeout_ack_required: '先に既定の停止時間を了承してください。',
  nothing_to_cancel: '待機中の手順はありません。',
  file_not_found: 'ファイルまたはフォルダーが見つかりません。',
  file_permission: 'SSH ユーザーにこの操作の権限がありません。',
  file_exists: '同じ名前のものがすでにあります。',
  file_changed:
    '開いた後に、サーバー側のファイルが変わりました。文章をコピーしてから開き直し、変更をもう一度加えてください。',
  file_too_large:
    '大きすぎます。開けるテキストファイルは 1 MiB まで、アップロードは 2 GiB までです。',
  file_not_text: 'テキストファイルではありません。ダウンロードはできます。',
  file_kind: '通常のファイルではありません。',
  folder_not_empty: 'フォルダーが空ではありません。Kumo が削除するのは空のフォルダーだけです。',
  file_path: '/ で始まる完全なパスを入力してください。',
  file_incomplete:
    '保存を確認できませんでした。以前の内容のコピーを、名前に「.kumo-backup-」を付けて同じフォルダーに残しました。',
  invalid_domain: '有効なドメイン名ではありません。',
  version_missing: 'そのバージョンはもうサーバーにありません。',
  version_files: 'プロジェクトが使うファイルが変わったため、そのバージョンには戻せません。',
  join_files:
    'そのプロジェクトは通常の 1 つの Compose ファイルから作られていないため、Kumo ではネットワークを追加できません。手動で追加してください。',
  join_taken:
    'プロジェクトにはすでに独自の override ファイルがあります。そこに手動でネットワークを追加してください。',
  join_names:
    '両方のプロジェクトに同じ名前のサービスがあり、Docker が混同するおそれがあります。公開したいプロジェクトの Compose ファイルでサービス名を変えてください。',
  join_network: 'プロキシに、プロジェクトが参加できる内部ネットワークがありません。',
  dns_lookup:
    'このネットワークからは公開 DNS サーバーの応答がなく、名前を確認できませんでした。サイトは動いている可能性があります。開いてみてください。',
  site_host: '有効な名前ではありません。例: app.example.com',
  site_taken: 'その名前のページがすでにこのプロキシにあります。Kumo は置き換えません。',
  site_missing: 'そのサイトは Kumo が公開したものではありません。',
  site_target: 'そのコンテナは稼働していないか、そのポートがありません。',
  site_redirect:
    '転送先は、このサーバーで公開済みで、さらに別の場所へ転送していないページにしてください。',
  site_used: 'この名前へ転送している他の名前があります。先にそちらの公開をやめてください。',
  site_closed:
    'プロキシがそのポートに接続できません。プロジェクトをプロキシと同じ Docker ネットワークに入れるか、Compose ファイルでポートを開いてください (プロキシがコンテナの場合は "127.0.0.1:" を付けません)。',
  proxy_not_ready: 'このプロキシでは Kumo から公開できません。',
  proxy_changed:
    'その間にプロキシの設定が変更されました。何も触れていません。もう一度試してください。',
  proxy_rejected: 'プロキシが変更を受け付けなかったため、設定を元のままにしました。',
  dns_missing: 'DNS アカウントに見つかりません。一覧を更新してください。',
  dns_token:
    'Cloudflare がトークンを認識しませんでした。全体をコピーし直すか、新しく作成してください。Cloudflare の回答:',
  dns_permission:
    'トークンは有効ですが、ドメインの一覧を取得できません。権限 Zone · Zone · Read を追加し、対象にドメインを含めてください。Cloudflare の回答:',
  dns_global_key:
    'それはトークンではなく Global API Key です。Cloudflare で「Create Token」を使ってください。トークンは cfut_ で始まります。',
  dns_token_format:
    'API トークンの全体ではないようです。通常は cfut_ または cfat_ で始まり、Cloudflare では作成時に一度しか表示されません。',
  dns_record: 'レコードが無効です。名前と内容を確認してください。',
  dns_changed: 'その間にレコードが変わりました。一覧を更新して確認し直してください。',
  dns_rejected: 'Cloudflare が変更を拒否しました。',
  dns_unreachable: 'DNS プロバイダーが応答しませんでした。再試行する前に更新してください。',
  import_name: '名前には英小文字・数字・ハイフン・アンダースコアを使ってください。',
  upload_compose:
    'ファイル内の Compose ファイルの名前が、このプロジェクトで使っているものと違います。名前を変えてからもう一度アップロードしてください。',
  upload_gone: 'そのアップロードはもうありません。もう一度アップロードしてください。',
  import_exists:
    '同じ名前のプロジェクトがすでにあります。置き換えるには、下で開いて「新しいバージョンをアップロード」を押してください。',
  import_url:
    'ユーザー名やパスワードを含まない https:// のアドレス、または git@サーバー:所有者/プロジェクト を使ってください。',
  resource_in_use:
    '停止中のものも含め、使っているコンテナがあります。先にコンテナを削除してください。',
  container_running: '削除する前にコンテナを停止してください。',
  network_builtin: 'このネットワークは Docker のもので、変更できません。',
  resource_gone: 'サーバーにはもうありません。一覧を更新してください。',
  invalid_asset: '名前・日付・費用を確認してください。ドメインは example.com のように入力します。',
  asset_exists: '同じ名前のものがすでにあります。',
  asset_not_found: '一覧にはもうありません。',
  asset_once: '次の日付がありません。',
  registry_silent:
    'そのドメインのレジストリは日付を公開していないか、応答しませんでした。手動で入力してください。',
  git_repo: 'このプロジェクトは Git リポジトリのものではありません。',
  git_key: 'サーバーで鍵を作成できませんでした。ssh-keygen と空き容量があるか確認してください。',
  git_target: 'プロジェクトのブランチまたはバージョンを選んでください。',
  import_archive: 'ファイルを読み取れないか、空か、安全でないパスを含んでいます。',
  import_limit: '大きすぎます。上限は 512 MiB、展開後 2 GiB、50,000 ファイルです。',
  import_missing: 'プロジェクトのフォルダーはもうありません。',
  import_incomplete: 'プロジェクトが完全に届かなかったため、作成していません。',
  import_empty: '取り込むものがありません。',
  not_imported: 'Kumo で取り込んだプロジェクトだけが対象です。',
  compose_source:
    'このプロジェクトを作ったファイルを特定できません。コンテナが別々のフォルダーから作られた可能性があります。',
  compose_files_missing:
    'プロジェクトのファイルがサーバーにないか、SSH ユーザーに読み取り権限がありません。Portainer などのツールで作った場合によくあります。',
  compose_unavailable: 'このサーバーでは SSH ユーザーが「docker compose」を実行できません。',
  compose_output:
    'この Docker Compose のバージョンは変更をシミュレーションできないか、Kumo が解釈できない形式で応答します。何も変えていません。',
  backup_busy: '別のコピーを作成中です。終わるまで待ってください。',
  backup_unavailable: 'バックアップ用のフォルダーが未設定です。',
  backup_disk: 'コピーをディスクに書き込めませんでした。空き容量を確認してください。',
  backup_unverified: 'コピーが不完全か、確認に通らなかったため破棄しました。',
  backup_container_missing: 'コンテナが存在しないか、稼働していません。',
  backup_space:
    'このコンピューターの空き容量が足りません。Kumo は常に 1 GB を残します。古いコピーを削除するか、残す数を減らしてください。',
  backup_cancelled: '取り消しました。',
  auto_needed: '先に自動更新をオンにしてください。',
  firewall_rule:
    'ルールを確認してください。1 つのポートまたは範囲と、203.0.113.5 や 10.0.0.0/8 のようなアドレスを使います。',
  task_invalid: 'タスクには 60 文字までの名前とコマンドが必要です。',
  task_schedule: 'そのスケジュールは無効か、実行されることがありません。',
  task_cron:
    'このサーバーには cron がありません。Ubuntu または Debian の場合: sudo apt install cron',
  task_denied: 'このサーバーでは、このユーザーに定期タスクが許可されていません。',
  task_changed: '同時にタスクが変更されました。もう一度試してください。',
  task_missing: 'そのタスクはもうありません。',
  task_running: 'タスクはすでに実行中です。',
  telegram_token:
    'Telegram がそのトークンを認識しません。@BotFather から全体をコピーしてください。',
  telegram_failed:
    'Telegram がメッセージを受け付けませんでした。ボットがブロックされていないか確認してください。',
  test_room: 'テストに必要なメモリまたはディスクの空きがサーバーにありません。',
  test_start:
    'このイメージでテスト用のデータベースを起動できませんでした。コピーの良し悪しとは関係ありません。',
  test_broken:
    'コピーを完全には復元できませんでした。今すぐ新しいコピーを作ってテストしてください。',
  firewall_on: 'すでにルールのあるファイアウォールがあるか、ufw がインストールされていません。',
  firewall_undone:
    'ファイアウォールを有効にすると、Kumo が接続できなくなりました。約 1 分でサーバーが自動的に無効に戻します。',
  linux_name: '英小文字・数字・- ・_ で 31 文字までにしてください。',
  linux_key: 'SSH 公開鍵 1 つではありません。.pub ファイルの、ssh- で始まる行です。',
  linux_taken: 'そのユーザーはすでにいます。',
  linux_gone: 'そのユーザーまたは鍵はもうありません。',
  linux_core:
    'Kumo がログインに使っているか、システムのユーザーまたは鍵です。ここからは変更できません。',
  linux_busy:
    'そのユーザーのプログラムが動いています。先にブロックし、プログラムを停止してください。',
  linux_failed: 'サーバーが変更を拒否しました。',
  database_name: '英小文字・数字・_ を使い、英字で始めてください。予約済みの名前もあります。',
  database_taken: 'そのデータベースまたはユーザーはすでにあります。',
  database_user: 'そのユーザーのパスワードはここからは変更できません。',
  database_failed: 'データベースが変更を拒否しました。',
  mail_invalid: 'サーバーとアドレスを確認してください。ユーザーとパスワードは両方とも必要です。',
  mail_reach: 'メールサーバーが安全な接続で応答しませんでした。名前とポートを確認してください。',
  mail_login:
    'メールサーバーがユーザーまたはパスワードを拒否しました。Gmail ではアプリ パスワードが必要です。',
  mail_refused: 'メールサーバーがメッセージを拒否しました。差出人と送信先を確認してください。',
  database_confirm: '名前を正確に入力してください。',
  database_core: 'それは Kumo からは削除しません。システムか管理者のものか、特殊な名前です。',
  database_gone: 'そのデータベースまたはユーザーはもうありません。',
  database_used:
    '接続中のプログラムがあります。先にそのプログラムを停止してから、もう一度試してください。',
  database_owns:
    'そのユーザーはまだデータベースを所有しているか、権限を持っています。先にデータベースを削除してください。',
  update_key: 'この Kumo には、バージョンを確認する鍵がありません。',
  update_reach: 'GitHub が応答しませんでした。後でもう一度試してください。',
  update_wait: 'GitHub から、しばらく待つよう求められています。1 時間後に試してください。',
  update_signature:
    '署名が正しくないバージョンがありました。Kumo は無視しました。手動でもインストールしないでください。',
  update_file: 'ダウンロードしたものが署名されたものと違うため、破棄しました。',
  update_disk: '新しいバージョンを保存できませんでした。ディスクの空き容量を確認してください。',
  update_missing: 'そのバージョンには、この Kumo 用のファイルがありません。',
  update_place:
    'そのバージョンのファイルは GitHub 以外の場所にあります。何もダウンロードしていません。',
  update_gone: 'そのバージョンはもう公開されていません。',
  maintenance: 'Kumo を更新中または移動中です。1 分後にもう一度試してください。',
  update_undone: '新しいバージョンが起動しなかったため、このバージョンとデータに戻りました。',
  update_failed: '問題が発生しましたが、何も変わっていません。',
  home_start: 'サーバーで Kumo が起動しませんでした。サーバー側はすべて元のままです。',
  home_build: 'サーバーで Kumo を準備できませんでした。下の最後の数行を確認してください。',
  home_data: 'Kumo のデータを送れませんでした。何も変わっていません。',
  home_stuck:
    '更新にも、元に戻す処理にも失敗しました。コピーは ~/kumo/kumo-control/copies にあります。',
  home_gone: 'そのサーバーに Kumo はありません。',
  home_refused: 'サーバーは Kumo を受け入れる準備ができていません。もう一度確認してください。',
  home_busy:
    'Kumo でまだ実行中のものがあります (操作・コピー・アップロード・開いているターミナル)。終わらせてからもう一度試してください。',
  home_port:
    'このコンピューターの別のプログラムがポート 8090 を使っています。閉じてからもう一度試してください。',
  home_permission: 'そのサーバーでは、コンテナの操作とターミナルの許可が必要です。',
  home_unavailable: 'この Kumo にはサーバー用のファイルが含まれていません。',
  home_elsewhere: 'Kumo はすでに別のサーバーで動いています。先にこちらに戻してください。',
  home_grant:
    'そのサーバーでは Kumo が動いています。「管理」権限を持つ人は Kumo の鍵を読み取り、すべてのサーバーに入れます。より低い権限にするか、その人を管理者にしてください。',
  home_factor:
    'Kumo をインターネットに公開する前に、すべての管理者が二要素認証を有効にする必要があります。',
  move_same: '別のサーバーを選んでください。',
  move_data: 'データを完全にはコピーできませんでした。',
  move_start: '新しいサーバーでプロジェクトが動きません。',
  move_permission: '両方のサーバーで、コンテナの操作とターミナルの許可が必要です。',
  oracle_config:
    '内容が不完全です。Oracle の表示どおり、user・fingerprint・tenancy・region が必要です。',
  oracle_key: 'そのファイルは秘密鍵ではないか、パスフレーズが付いています。',
  oracle_pair:
    'キーがその設定と対応していません。そのキーを追加したときにダウンロードしたファイルを使ってください。',
  oracle_login:
    'Oracle がキーを拒否しました。新しいキーは有効になるまで数分かかります。コンピューターの時計が正しいかも確認してください。',
  oracle_denied:
    'Oracle のユーザーに権限が足りません。ポリシーと、ユーザーがグループに入っているかを確認してください。反映には数分かかります。',
  oracle_busy: 'Oracle から、少し待つよう求められています。',
  oracle_changed: '同時に Oracle 側で変更がありました。もう一度試してください。',
  oracle_offline: 'Oracle が応答しませんでした。',
  oracle_rejected: 'Oracle が変更を受け付けませんでした。',
  oracle_not_here:
    'Oracle でこのサーバーのアドレスが見つかりません。別のアカウントかリージョンにあるか、ユーザーにまだ見えていません。',
  oracle_full: 'このサーバーには、Oracle の上限である 5 つのセキュリティグループがすでにあります。',
  oracle_not_ours:
    'そのルールは Kumo が作ったものではありません。Oracle のコンソールで変更してください。',
  oracle_missing: 'Oracle のアカウントが接続されていません。',
  firewall_kind: 'Kumo はこのファイアウォールを変更できません。',
  firewall_ssh: 'そのルールは Kumo からは削除しません。サーバーに入る経路の可能性があります。',
  firewall_gone: 'その間にルールが変わりました。更新してもう一度試してください。',
  firewall_failed: 'ファイアウォールが変更を受け付けませんでした。',
  copy_source:
    'コピーできるのは、通常の Compose ファイルが 1 つだけで、独自の override がない Git のプロジェクトです。',
  copy_shared: 'コピーできません。テスト版がこのプロジェクトと同じものを使ってしまいます:',
  copy_compose:
    'Compose がそのブランチのファイルを受け付けないか、Compose が 2.24.4 より古いバージョンです。',
  copy_clone: 'リポジトリをダウンロードできませんでした。ブランチがあるか確認してください。',
  invalid_variables: '保存できない値があります。それぞれ 1 行で入力してください。',
  database_silent: 'データベースがログインを拒否したか、応答しませんでした。',
  backup_login: 'このデータベースのパスワードがコンテナに見つかりませんでした。',
  offsite_invalid:
    '2 つ目の保存先に無効な値があります。アドレスは https で、パスを含めないでください。',
  offsite_failed:
    '2 つ目の保存先が応答しないか、ファイルを拒否しました。アドレス・バケット・リージョンを確認してください。',
  offsite_login:
    '2 つ目の保存先がキーを拒否したか、キーにそのバケットへの書き込み権限がありません。',
  offsite_gone:
    '2 つ目の保存先が見つかりません。ディスクが接続されているか、フォルダーやバケットがあるか確認してください。',
  offsite_same:
    'それは Kumo がすでに使っているフォルダーです。別のディスクのフォルダーを選んでください。',
  service_core:
    'このサービスに対して、その操作は行いません。サーバーに接続できなくなるおそれがあります。',
  service_missing: 'そのサービスはありません。',
  service_tool: 'このサーバーは systemd を使っていません。',
  service_sudo: 'SSH ユーザーが、systemctl をパスワードなしの sudo で使える必要があります。',
  service_action: 'その操作は許可されていません。',
  backup_idle: '実行中のものはありません。',
  backup_folders: 'コンテナ内の完全なパスで、フォルダーを 1 つ以上選んでください。',
  backup_folder_gone: 'コンテナからなくなったフォルダーがあります。',
  backup_broken:
    'サーバーがフォルダーの送信を途中でやめました。読み取り中にファイルが変わった場合によく起こります。コピーは破棄しました。もう一度試すか、先にプログラムを停止してください。',
  restore_half:
    '復元が途中で止まりました。一部のファイルはすでに置かれている可能性があります。コピーは無事です。サーバーの空き容量を確認して、もう一度行ってください。',
  restore_running: 'ファイルを置き換える前にコンテナを停止してください。',
  backup_engine: 'Kumo はこのデータベースをコピーできません。',
  backup_disabled: 'このサーバーではバックアップが有効になっていません。',
  backup_dump:
    'データベースがコピーを拒否しました。イメージにツールがないか、パスワードが変わった可能性があります。',
  interrupted: 'Kumo が終了したため中断しました。',
  invalid_plan: 'コピーの数が無効です。',
  weak_passphrase: '12 文字以上にしてください。',
  wrong_passphrase: 'パスフレーズが違うか、ファイルが壊れています。',
  export_failed: '設定を書き出せませんでした。',
  import_failed:
    '読み込みが途中で止まりました。もう一度行ってください。足りないものだけが追加されます。',
  transfer_limit: '同時に行っている転送が多すぎます。',
  check_limit: 'そのアドレスは追加済みか、すでに 20 件あります。',
  invalid_url: 'https://example.com のような完全なアドレスを入力してください。',
  invalid_webhook: 'Discord のウェブフックのアドレスではありません。',
  webhook_failed:
    'Discord がメッセージを受け付けませんでした。ウェブフックがまだあるか確認してください。',
  monitor_failed: '監視データを読み取りまたは保存できませんでした。',
  invalid_container: 'コンテナ ID が無効です。',
  server_not_found: 'サーバーが見つかりません。',
  server_read_failed: 'サーバーを読み取れませんでした。',
  server_list_failed: 'サーバーの一覧を取得できませんでした。',
  credential_failed: '認証情報のエラーです。マスターキーを確認してください。',
  register_failed: '登録を保存できませんでした。重複がないか確認し、更新してください。',
  control_failed: '権限を更新できませんでした。',
  unlink_failed: 'サーバーの接続を解除できませんでした。',
  job_persist_failed: 'ジョブを記録できませんでした。再試行する前にジョブを確認してください。',
  jobs_read_failed: 'ジョブを読み取れませんでした。',
  job_not_found: 'ジョブが見つかりません。',
  audit_read_failed: '監査イベントを読み取れませんでした。',
  network_error: 'Kumo Control に接続できません。接続を確認してください。',
  internal_error: '内部エラーです。Kumo のログを確認してください。',
  unavailable: 'サービスを利用できません。',
  forbidden: '許可されていない操作です。',
  not_found: 'リソースが見つかりません。',
  conflict: '操作が競合しました。',
};
