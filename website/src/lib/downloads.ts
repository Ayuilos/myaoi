export const RELEASE_VERSION = "0.2.4"
export const RELEASE_TAG = `v${RELEASE_VERSION}`

const DEFAULT_CF_BASE = "https://myaoi-dl.ayuilos.me"

export const CF_DOWNLOAD_BASE =
  (import.meta.env.VITE_CF_DOWNLOAD_BASE as string | undefined)?.replace(/\/+$/, "") ||
  DEFAULT_CF_BASE

export const GITHUB_RELEASE_BASE = "https://github.com/ayuilos/myaoi/releases"

function cfAssetUrl(filename: string) {
  return `${CF_DOWNLOAD_BASE}/${RELEASE_TAG}/${filename}`
}

function githubAssetUrl(filename: string) {
  return `${GITHUB_RELEASE_BASE}/download/${RELEASE_TAG}/${filename}`
}

export const DOWNLOADS = {
  macArm64: {
    filename: `myaoi-${RELEASE_VERSION}-arm64.dmg`,
    cf: cfAssetUrl(`myaoi-${RELEASE_VERSION}-arm64.dmg`),
    github: githubAssetUrl(`myaoi-${RELEASE_VERSION}-arm64.dmg`),
  },
  macAmd64: {
    filename: `myaoi-${RELEASE_VERSION}-amd64.dmg`,
    cf: cfAssetUrl(`myaoi-${RELEASE_VERSION}-amd64.dmg`),
    github: githubAssetUrl(`myaoi-${RELEASE_VERSION}-amd64.dmg`),
  },
  winAmd64: {
    filename: `myaoi-setup-${RELEASE_VERSION}-amd64.exe`,
    cf: cfAssetUrl(`myaoi-setup-${RELEASE_VERSION}-amd64.exe`),
    github: githubAssetUrl(`myaoi-setup-${RELEASE_VERSION}-amd64.exe`),
  },
  linuxDeb: {
    filename: `myaoi_${RELEASE_VERSION}_amd64.deb`,
    cf: cfAssetUrl(`myaoi_${RELEASE_VERSION}_amd64.deb`),
    github: githubAssetUrl(`myaoi_${RELEASE_VERSION}_amd64.deb`),
  },
  githubReleasesPage: `${GITHUB_RELEASE_BASE}/tag/${RELEASE_TAG}`,
} as const
