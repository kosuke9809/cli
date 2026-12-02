# GCM対応 gh のリリースとインストール

社内フォーク版 `gh` は GitHub Releases で配布します。仕様は [gcm-fork.md](gcm-fork.md) を参照してください。

## インストール

前提として、Git と Git Credential Manager（GCM）が導入済みで、GCM で GitHub にサインイン済みであることが必要です。
対応環境は Linux と macOS の `amd64` / `arm64` です。

### 最新版

```sh
curl -fsSL https://github.com/kosuke9809/cli/releases/latest/download/install-gcm.sh | sh
```

`wget` しかない環境では次のようにします。

```sh
wget -qO- https://github.com/kosuke9809/cli/releases/latest/download/install-gcm.sh | sh
```

スクリプトは OS とアーキテクチャを判定してアーカイブをダウンロードし、`checksums.txt` の SHA-256 と照合してから `gh` を配置します。
GCM が見つからない場合は警告を表示します。

| 環境変数 | 既定値 | 内容 |
| --- | --- | --- |
| `GH_GCM_VERSION` | `latest` | インストールするリリースのタグ（例: `v2.83.0-gcm.1`） |
| `GH_GCM_INSTALL_DIR` | `/usr/local/bin` | インストール先ディレクトリ |
| `GH_GCM_REPO` | `kosuke9809/cli` | リリースを公開しているリポジトリ |
| `GH_GCM_BASE_URL` | なし | ダウンロード元の URL。社内ミラーなどに `gh_<os>_<arch>.tar.gz` と `checksums.txt` を置いた場合に指定（`GH_GCM_REPO` と `GH_GCM_VERSION` より優先） |

```sh
# バージョンを固定し、root 権限なしでホームディレクトリに入れる例
curl -fsSL https://github.com/kosuke9809/cli/releases/latest/download/install-gcm.sh \
  | GH_GCM_VERSION=v2.83.0-gcm.1 GH_GCM_INSTALL_DIR="$HOME/.local/bin" sh
```

### コンテナ（Dockerfile）

GCM を導入済みのベースイメージに対して、次の 1 行で導入できます。

```dockerfile
RUN curl -fsSL https://github.com/kosuke9809/cli/releases/latest/download/install-gcm.sh | GH_GCM_VERSION=v2.83.0-gcm.1 sh
```

イメージの再現性のため、Dockerfile では `GH_GCM_VERSION` でバージョンを固定することを推奨します。
バイナリは静的リンク（`CGO_ENABLED=0`）のため、glibc / musl のどちらのベースイメージでも動作します。

### 手動でのインストール

リリースページから `gh_<os>_<arch>.tar.gz` と `checksums.txt` をダウンロードし、照合してから展開します。

```sh
sha256sum --check --ignore-missing checksums.txt   # macOS: shasum -a 256 --check --ignore-missing checksums.txt
tar -xzf gh_linux_amd64.tar.gz
install -m 755 gh_linux_amd64/bin/gh /usr/local/bin/gh
```

### 来歴（provenance）の検証

リリースの各アーカイブには GitHub Artifact Attestations による来歴証明が付いています。

```sh
gh attestation verify gh_linux_amd64.tar.gz --repo kosuke9809/cli
```

## リリース手順（メンテナー向け）

### 初回セットアップ

リリース用ワークフローは `.github/gcm-release.yml` に置いてあります。
有効にするには、ワークフロー権限を持つアカウントで `.github/workflows/gcm-release.yml` に移動してください。

```sh
git checkout trunk && git pull
git mv .github/gcm-release.yml .github/workflows/gcm-release.yml
git commit -m "Enable the GCM release workflow"
git push origin trunk
```

GitHub の Web 画面で、ファイルを編集してパスを変更しても移動できます。

### タグの命名

`v<ベースにしたアップストリームのバージョン>-gcm.<連番>` とします（例: `v2.83.0-gcm.1`）。
`gh --version` にこのバージョンが表示されるため、アップストリームと社内版のリビジョンを識別できます。

### 承認済みホスト

配布バイナリに埋め込む承認済みホストは、リポジトリ変数 `GCM_ALLOWED_HOSTS`（カンマ区切り）で設定します。
未設定の場合は `github.com` です。

```sh
gh variable set GCM_ALLOWED_HOSTS --body "github.com,ghe.example.com" -R kosuke9809/cli
```

### リリースの実行

```sh
git checkout trunk && git pull
git tag v2.83.0-gcm.1
git push origin v2.83.0-gcm.1
```

タグを push すると `.github/workflows/gcm-release.yml` が次を実行します。

1. `go test ./...`
2. ビルドしたバイナリで認証関連の制限が有効であることの確認
   （`gh auth token` などが無効化メッセージで失敗し、`gh auth status --show-token` が拒否されること）
3. GoReleaser（`.goreleaser.gcm.yml`）による Linux / macOS 向けアーカイブ、`checksums.txt`、`install-gcm.sh` の公開
4. アーカイブの来歴証明の作成

アップストリームの `.goreleaser.yml` と `deployment.yml` は変更していません。追従時の衝突を避けるため、フォーク用の設定は別ファイルにしています。

### 制約

- macOS のバイナリはコード署名・公証をしていません。`curl` で取得した場合は Gatekeeper の隔離属性が付かないため、そのまま実行できます。ブラウザでダウンロードした場合は `xattr -d com.apple.quarantine gh` が必要になることがあります。
- Windows 向けのビルドは含めていません。
