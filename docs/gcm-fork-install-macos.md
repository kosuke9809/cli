# GCM対応 gh の導入手順（macOS）

社内フォーク版 `gh`（認証情報を Git Credential Manager からのみ取得する版）を macOS に導入する手順です。
フォークの仕様は [gcm-fork.md](gcm-fork.md) を参照してください。

リリース済みのバイナリを使う場合は、手順 1 から 3 を済ませたあと、手順 4 の代わりに次の 1 行でインストールできます（詳細は [リリースとインストール](gcm-fork-release.md)）。

```sh
curl -fsSL https://github.com/kosuke9809/cli/releases/latest/download/install-gcm.sh | GH_GCM_INSTALL_DIR="$HOME/.local/bin" sh
```

以下は、ソースからビルドする手順です。

## 前提

- Homebrew がインストールされていること
- GitHub のアカウントがあること

## 1. 必要なツールのインストール

```sh
brew install git go
brew install --cask git-credential-manager
```

Git Credential Manager（GCM）の cask は、インストール時に Git の credential helper として自動で設定されます。
次のコマンドで確認します。

```sh
git config --global credential.helper   # GCM のパスが表示されればOK
git credential-manager --version
```

Go は `go.mod` の `toolchain` 指定に従い、必要なバージョン（1.27.4）が自動で取得されます。

## 2. 公式 gh のアンインストール

公式版とフォーク版はどちらもコマンド名が `gh` のため、公式版が残っていると混同の原因になります。

```sh
brew uninstall gh 2>/dev/null
which gh   # 何も表示されなければOK
```

## 3. GCM で GitHub にサインイン

```sh
git credential-manager github login --url https://github.com
```

ブラウザが開くので認証します。認証情報は macOS のキーチェーンに保存され、GCM が管理します。

## 4. ビルドとインストール

```sh
git clone https://github.com/kosuke9809/cli.git ~/src/gh-gcm
cd ~/src/gh-gcm
make install prefix=$HOME/.local
```

`$HOME/.local/bin/gh` に本体、`$HOME/.local/share` に man ページとシェル補完がインストールされます。

### github.com 以外のホストを使う場合

承認済みホストはビルド時に指定します（既定は `github.com` のみ）。

```sh
rm -f bin/gh
GO_LDFLAGS="-X github.com/cli/cli/v2/internal/credential/gcm.allowedHosts=github.com,ghe.example.com" \
  make install prefix=$HOME/.local
```

`bin/gh` が残っていると、ビルドスクリプトが最新と判断して再ビルドしません。ホスト設定を変えるときは先に削除してください。

## 5. PATH の設定（zsh）

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc
source ~/.zshrc
which gh   # ~/.local/bin/gh と表示されればOK
```

## 6. 動作確認

```sh
gh auth status          # git-credential-manager 経由でログイン済みと表示されればOK
gh auth token           # 「disabled」エラーになれば制限が有効
gh pr list -R cli/cli   # 通常のコマンドが使えること
```

## 更新

```sh
cd ~/src/gh-gcm
git pull
rm -f bin/gh
make install prefix=$HOME/.local
```

## アンインストール

```sh
cd ~/src/gh-gcm
make uninstall prefix=$HOME/.local
```

GCM に保存された認証情報は gh とは独立しています。削除する場合は `git credential-manager github logout <ユーザー名>` を実行します。

## トラブルシューティング

| 表示 | 対処 |
| --- | --- |
| `Git Credential Manager is required ...` | GCM が見つかりません。手順 1 を実施し、`git credential-manager --version` が動作するか確認してください。 |
| `Git Credential Manager has no credential for github.com` | 手順 3 のサインインを実施してください。 |
| `Try authenticating with: git credential-manager github login ...` | トークンが無効です。手順 3 のサインインをやり直してください。 |
| 公式版の `gh` が動く | `which -a gh` で場所を確認し、`~/.local/bin` が PATH の先頭にあるようにしてください。 |
