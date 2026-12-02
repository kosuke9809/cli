# GCM対応 GitHub CLI（社内フォーク）

このフォークは、認証情報の取得元を Git Credential Manager（GCM）に限定し、CLI の標準機能による認証情報の出力・保存を無効化した `gh` です。
設計書「GCM対応 GitHub CLI 設計書」の実装であり、アップストリームとの差分を最小に保つことを優先しています。

インストールは [リリースとインストール](gcm-fork-release.md)（Linux・macOS・コンテナ）、ソースからのビルドは [macOS 向け導入手順](gcm-fork-install-macos.md) を参照してください。

## 認証情報の取得

- 認証情報は `git credential-manager get` を Git Credential Helper Protocol（`protocol=https` / `host=<host>`）で呼び出して取得します（`internal/credential/gcm`）。
  - `git` 経由で起動するため、PATH 上の GCM と Git for Windows 同梱の GCM の両方を検出します。
  - 他の credential helper（`store`、`gh auth git-credential` など）は参照しません。
- 取得した認証情報はプロセス内メモリにのみ保持し、ホストごとに 1 回だけ GCM に問い合わせます（失敗結果も同様にキャッシュ）。
- GCM の子プロセスには `GH_TOKEN` / `GITHUB_TOKEN` / `GH_ENTERPRISE_TOKEN` / `GITHUB_ENTERPRISE_TOKEN` を渡しません。
- 環境変数・設定ファイル（`hosts.yml` の `oauth_token`）・gh のキーリングエントリは取得元として使用せず、フォールバックもしません。

### Fail Closed

承認済みホストへのリクエストで GCM から認証情報を取得できない場合（GCM 未インストール、認証情報未登録、GCM のエラー）、
HTTP リクエストは送信されずにエラー終了します（未認証リクエストとして送信しません）。

| 状況 | 振る舞い |
| --- | --- |
| GCM 未インストール | エラー終了し、GCM のインストールを案内 |
| 認証情報未登録 | エラー終了し、`git credential-manager github login --url https://<host>` を案内 |
| GCM の失敗 | エラー終了（GCM の stderr の 1 行目のみ表示。stdout は表示しない） |
| API 401 | `git credential-manager github login --url https://<host>` を案内 |
| 承認されていないホスト | GCM に問い合わせず、認証情報を付与しない |

## 承認済みホスト

承認済みホストはビルド時に `-ldflags -X` で設定します（既定値は `github.com`）。環境変数や設定ファイルでは変更できません。

```sh
rm -f bin/gh   # build.go は bin/gh が最新だと再ビルドしないため
GO_LDFLAGS="-X github.com/cli/cli/v2/internal/credential/gcm.allowedHosts=github.com,ghe.example.com" make
```

- 認証情報は、正規化後のリクエスト先ホストが承認済みホストの場合にのみ付与します。
- `hosts.yml` の `api_host` による API 接続先の変更は、変更先が承認済みホストでない限り認証情報の解決に使われません。
- `gh auth status` などが列挙するホストは承認済みホストです。

## 制限されるコマンド・機能

| コマンド・機能 | 対応 |
| --- | --- |
| `gh auth login` / `logout` / `refresh` / `switch` / `token` / `setup-git` / `git-credential` | 引数・ヘルプは維持し、実行時にエラー（終了コード 1） |
| `gh auth status` | GCM の認証情報で提供。`--show-token` はエラー。トークンはマスク表示、JSON 出力には含めない |
| `gh extension`（全サブコマンド） | エラー。インストール済み拡張機能・公式拡張スタブは登録しない |
| `gh config get oauth_token` | エラー |
| テレメトリ | 既定で無効（`gh config set telemetry enabled` または `GH_TELEMETRY=enabled` で有効化） |
| `GH_TOKEN` などのトークン環境変数 | 無視 |
| Git 操作（`gh repo clone`、`gh pr checkout` など） | `gh` を credential helper として注入せず、ユーザーの Git 設定（GCM）をそのまま使用 |

`GH_DEBUG=api` のログでは `Authorization` ヘッダーはマスクされます（httpretty の既定動作。テストで検証）。

## 変更箇所

| パス | 内容 |
| --- | --- |
| `internal/credential/gcm/` | GCM Credential Adapter、承認済みホスト |
| `internal/config/config.go` | 認証情報の取得元を GCM に限定 |
| `internal/config/test.go` | 既存テスト用にアップストリームの保存方式を有効化（`legacyStore`、テスト専用） |
| `api/http_client.go` | GCM 失敗時の Fail Closed |
| `git/client.go`, `internal/run/stub.go` | credential helper の注入を廃止 |
| `pkg/cmd/auth/` | 認証コマンドの無効化、`status --show-token` の無効化 |
| `pkg/cmd/root/` | 拡張機能の無効化、ヘルプ文言 |
| `pkg/cmd/config/get/` | `oauth_token` の出力禁止 |
| `internal/ghcmd/cmd.go` | 再認証案内を GCM に変更 |

`internal/config` は、テスト用コンストラクタ以外では常に GCM モード（ゼロ値）で動作します。
アップストリームの保存方式（キーリング・設定ファイル・環境変数）のテストを残すことで、アップストリーム追従時の衝突を減らしています。

## 未対応・要検討事項

- `gh agent-task` は gh のデバイスフローで取得した OAuth トークンを要求するため、GCM の認証情報では利用できません。
- `gh codespace` の認証情報の受け渡し経路は未評価です。
- API のスコープ不足時のメッセージは、アップストリームの `gh auth refresh -s ...` の案内のままです。
- 複数アカウントには対応していません（GCM のアカウント選択に委譲）。
- バージョン表記での社内版リビジョンの識別、配布物の署名・チェックサム、アップストリーム追従 CI は未実装です。
- 本 CLI はプロセスメモリ上の認証情報や、同一権限のプロセスによる GCM への直接アクセスからは保護しません（設計書 7.3）。
