#!/usr/bin/env node

import { execFileSync, spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
    chmodSync,
    existsSync,
    mkdirSync,
    mkdtempSync,
    readFileSync,
    renameSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { homedir, tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const REPO = "jakubwarkusz/t3cord";

function readVersion() {
    const pkgPath = join(dirname(fileURLToPath(import.meta.url)), "..", "package.json");
    const pkg = JSON.parse(readFileSync(pkgPath, "utf8"));
    return pkg.version;
}

function resolvePlatformTarget() {
    const osMap = {
        darwin: "darwin",
        linux: "linux",
        win32: "windows",
    };
    const archMap = {
        arm64: "arm64",
        x64: "amd64",
    };

    const goos = osMap[process.platform];
    const goarch = archMap[process.arch];
    if (!goos || !goarch || (goos === "windows" && goarch === "arm64")) {
        throw new Error(
            `Unsupported platform: ${process.platform}/${process.arch}. Build from source with: go install github.com/${REPO}/cmd/t3cord@latest`,
        );
    }

    return {
        goos,
        goarch,
        ext: goos === "windows" ? "zip" : "tar.gz",
        binName: goos === "windows" ? "t3cord.exe" : "t3cord",
    };
}

function resolveCacheBinaryPath(version, binName) {
    if (process.env.T3CORD_BINARY_PATH) {
        return process.env.T3CORD_BINARY_PATH;
    }

    let baseDir;
    if (process.platform === "win32") {
        baseDir = process.env.LOCALAPPDATA || join(homedir(), "AppData", "Local");
    } else {
        baseDir = process.env.XDG_CACHE_HOME || join(homedir(), ".cache");
    }
    return join(baseDir, "t3cord", "bin", `v${version}`, binName);
}

async function downloadBuffer(url) {
    const res = await fetch(url, {
        headers: { "User-Agent": "t3cord-npm-launcher" },
        redirect: "follow",
    });
    if (!res.ok) {
        throw new Error(`Failed to download ${url} (HTTP ${res.status})`);
    }
    return Buffer.from(await res.arrayBuffer());
}

function verifyChecksum(archiveBytes, archiveName, checksumsText) {
    const expectedLine = checksumsText
        .split(/\r?\n/)
        .map((line) => line.trim())
        .find((line) => line.endsWith(`  ${archiveName}`) || line.endsWith(` ${archiveName}`));

    if (!expectedLine) {
        throw new Error(`Checksum entry not found for ${archiveName}`);
    }

    const expectedHash = expectedLine.split(/\s+/)[0].toLowerCase();
    const actualHash = createHash("sha256").update(archiveBytes).digest("hex").toLowerCase();
    if (actualHash !== expectedHash) {
        throw new Error(
            `Checksum mismatch for ${archiveName}: expected ${expectedHash}, got ${actualHash}`,
        );
    }
}

function extractArchive(archivePath, extractDir, ext) {
    if (ext === "tar.gz") {
        execFileSync("tar", ["-xzf", archivePath, "-C", extractDir], { stdio: "ignore" });
        return;
    }

    try {
        execFileSync("tar", ["-xf", archivePath, "-C", extractDir], { stdio: "ignore" });
    } catch {
        execFileSync(
            "powershell",
            [
                "-NoProfile",
                "-Command",
                `Expand-Archive -Path '${archivePath.replaceAll("'", "''")}' -DestinationPath '${extractDir.replaceAll("'", "''")}' -Force`,
            ],
            { stdio: "ignore" },
        );
    }
}

async function ensureBinary(version) {
    const target = resolvePlatformTarget();
    const binPath = resolveCacheBinaryPath(version, target.binName);
    if (existsSync(binPath)) {
        return binPath;
    }

    const archiveName = `t3cord_${version}_${target.goos}_${target.goarch}.${target.ext}`;
    const baseUrl = `https://github.com/${REPO}/releases/download/v${version}`;

    process.stderr.write(`[t3cord] Downloading v${version} (${target.goos}/${target.goarch})...\n`);

    const [archiveBytes, checksumsBytes] = await Promise.all([
        downloadBuffer(`${baseUrl}/${archiveName}`),
        downloadBuffer(`${baseUrl}/checksums.txt`),
    ]);

    verifyChecksum(archiveBytes, archiveName, checksumsBytes.toString("utf8"));

    const tempDir = mkdtempSync(join(tmpdir(), "t3cord-dl-"));
    try {
        const archivePath = join(tempDir, archiveName);
        const extractDir = join(tempDir, "out");
        mkdirSync(extractDir, { recursive: true });
        writeFileSync(archivePath, archiveBytes);

        extractArchive(archivePath, extractDir, target.ext);

        const extractedBin = join(extractDir, target.binName);
        if (!existsSync(extractedBin)) {
            throw new Error(`Extracted archive did not contain ${target.binName}`);
        }

        mkdirSync(dirname(binPath), { recursive: true });
        if (process.platform !== "win32") {
            chmodSync(extractedBin, 0o755);
        }

        try {
            renameSync(extractedBin, binPath);
        } catch {
            writeFileSync(binPath, readFileSync(extractedBin));
            if (process.platform !== "win32") {
                chmodSync(binPath, 0o755);
            }
        }
    } finally {
        rmSync(tempDir, { recursive: true, force: true });
    }

    return binPath;
}

async function main() {
    const version = readVersion();
    const binPath = await ensureBinary(version);

    const child = spawn(binPath, process.argv.slice(2), {
        stdio: "inherit",
    });

    const signals = ["SIGINT", "SIGTERM", "SIGHUP"];
    const handlers = new Map();
    for (const sig of signals) {
        const handler = () => {
            if (!child.killed) {
                child.kill(sig);
            }
        };
        handlers.set(sig, handler);
        process.on(sig, handler);
    }

    const cleanup = () => {
        for (const [sig, handler] of handlers) {
            process.off(sig, handler);
        }
    };

    await new Promise((resolve, reject) => {
        child.once("error", (err) => {
            cleanup();
            reject(err);
        });
        child.once("exit", (code, signal) => {
            cleanup();
            if (signal) {
                process.kill(process.pid, signal);
                resolve();
                return;
            }
            process.exitCode = code ?? 1;
            resolve();
        });
    });
}

main().catch((error) => {
    const message = error instanceof Error ? error.message : String(error);
    process.stderr.write(`[t3cord] ${message}\n`);
    process.exit(1);
});
