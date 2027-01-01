export type ArtifactTarget =
  | { model: "native"; os: string; arch: string; runtime: string | null }
  | { model: "runtime"; os: string | null; arch: string | null; runtime: string }
  | { model: "source"; os: string | null; arch: string | null; runtime: string | null };

export type UnknownTarget = {
  model: "unknown";
  os: null;
  arch: null;
  runtime: null;
};

export type ReleaseBuildInfo = {
  version: string;
  commit: string;
  date: string;
  target: ArtifactTarget;
};

export type DevelopmentBuildInfo = {
  version: "dev";
  commit: string | null;
  date: string | null;
  target: ArtifactTarget | UnknownTarget;
};

// Validate SemVer, full commit IDs, and UTC timestamps at the resolution boundary.
export type BuildInfo = ReleaseBuildInfo | DevelopmentBuildInfo;

export const nativeBuildInfo = {
  version: "1.2.3",
  commit: "0123456789abcdef0123456789abcdef01234567",
  date: "2027-01-01T10:00:00Z",
  target: { model: "native", os: "linux", arch: "amd64", runtime: null },
} satisfies ReleaseBuildInfo;

export const nodeBuildInfo = {
  ...nativeBuildInfo,
  target: { model: "runtime", os: null, arch: null, runtime: "node" },
} satisfies ReleaseBuildInfo;

export const sourceBuildInfo = {
  ...nativeBuildInfo,
  target: { model: "source", os: null, arch: null, runtime: "python" },
} satisfies ReleaseBuildInfo;

export const developmentBuildInfo = {
  version: "dev",
  commit: null,
  date: null,
  target: { model: "unknown", os: null, arch: null, runtime: null },
} satisfies DevelopmentBuildInfo;
