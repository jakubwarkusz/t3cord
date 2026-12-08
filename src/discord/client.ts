import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { createConnection, type Socket } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
	DISCORD_IPC_OPCODE,
	type DiscordActivity,
	type DiscordIpcFrame,
} from "../types/discord.ts";
import { decodeIpcFrames, encodeIpcFrame } from "./protocol.ts";

/** Configuration for connecting to the local Discord desktop IPC socket. */
export type DiscordIpcClientOptions = {
	/** Discord Application Client ID used in the IPC handshake. */
	readonly clientId: string;
	/** Process ID reported to Discord with `SET_ACTIVITY`. Defaults to `process.pid`. */
	readonly pid?: number | undefined;
	/** Optional logger callback for connection lifecycle events. */
	readonly onLog?: ((message: string) => void) | undefined;
};

function getDarwinUserTempDir(): string | undefined {
	try {
		const dir = execFileSync("getconf", ["DARWIN_USER_TEMP_DIR"], {
			encoding: "utf8",
			timeout: 1_000,
		}).trim();
		return dir.length > 0 ? dir : undefined;
	} catch {
		return undefined;
	}
}

/** Returns candidate Discord IPC socket or named-pipe paths for the current OS. */
export function getDiscordIpcPaths(
	platform: NodeJS.Platform = process.platform,
	env: NodeJS.ProcessEnv = process.env,
): readonly string[] {
	const paths: string[] = [];

	if (platform === "win32") {
		for (let i = 0; i < 10; i += 1) {
			paths.push(`\\\\?\\pipe\\discord-ipc-${i}`);
		}
		return paths;
	}

	const baseDirs = new Set<string>();
	const candidates = [
		env.XDG_RUNTIME_DIR,
		env.TMPDIR,
		platform === "darwin" ? getDarwinUserTempDir() : undefined,
		tmpdir(),
		env.TMP,
		env.TEMP,
		"/tmp",
	];

	for (const candidate of candidates) {
		if (candidate && candidate.length > 0) {
			baseDirs.add(candidate.replace(/\/+$/, ""));
		}
	}

	const subPaths = [
		"",
		"app/com.discordapp.Discord",
		"snap.discord",
		"snap.discord-canary",
		"snap.discord-ptb",
	];

	for (const dir of baseDirs) {
		for (const sub of subPaths) {
			for (let i = 0; i < 10; i += 1) {
				paths.push(
					sub.length > 0
						? join(dir, sub, `discord-ipc-${i}`)
						: join(dir, `discord-ipc-${i}`),
				);
			}
		}
	}

	return paths;
}

function connectSocket(path: string, timeoutMs: number): Promise<Socket> {
	return new Promise((resolve, reject) => {
		const socket = createConnection(path);
		const timer = setTimeout(() => {
			socket.destroy();
			reject(new Error(`Timed out connecting to ${path}`));
		}, timeoutMs);

		socket.once("connect", () => {
			clearTimeout(timer);
			resolve(socket);
		});

		socket.once("error", (error) => {
			clearTimeout(timer);
			socket.destroy();
			reject(error);
		});
	});
}

/** Zero-dependency local Discord IPC client supporting handshake, activity updates, and ping/pong. */
export class DiscordIpcClient {
	readonly #clientId: string;
	readonly #pid: number;
	readonly #onLog: ((message: string) => void) | undefined;
	#socket: Socket | null = null;
	#buffer: Buffer = Buffer.alloc(0);
	#ready = false;
	#lastPayloadHash: string | null = null;

	constructor(options: DiscordIpcClientOptions) {
		this.#clientId = options.clientId;
		this.#pid = options.pid ?? process.pid;
		this.#onLog = options.onLog;
	}

	/** Whether the client has completed the IPC handshake and holds an open socket. */
	public get isConnected(): boolean {
		return this.#socket !== null && this.#ready;
	}

	/** Scans candidate Discord IPC slots and completes the v1 handshake with the first available client. */
	public async connect(): Promise<boolean> {
		if (this.isConnected) {
			return true;
		}

		this.disconnect();
		const paths = getDiscordIpcPaths();

		for (const path of paths) {
			try {
				const socket = await connectSocket(path, 1_000);
				await this.#performHandshake(socket);
				this.#socket = socket;
				this.#ready = true;
				this.#lastPayloadHash = null;
				this.#onLog?.(`Connected to Discord IPC at ${path}`);
				return true;
			} catch {
				// Try next IPC slot
			}
		}

		return false;
	}

	/** Sends a deduplicated `SET_ACTIVITY` frame to Discord. Pass `null` to clear the status. */
	public setActivity(activity: DiscordActivity | null): boolean {
		if (!this.isConnected || !this.#socket) {
			return false;
		}

		const hash = JSON.stringify(activity);
		if (hash === this.#lastPayloadHash) {
			return true;
		}

		const payload: Record<string, unknown> = {
			cmd: "SET_ACTIVITY",
			args: {
				pid: this.#pid,
				activity,
			},
			nonce: randomUUID(),
		};

		try {
			this.#socket.write(encodeIpcFrame(DISCORD_IPC_OPCODE.FRAME, payload));
			this.#lastPayloadHash = hash;
			return true;
		} catch {
			this.disconnect();
			return false;
		}
	}

	/** Clears the active Discord Rich Presence card. */
	public clearActivity(): boolean {
		return this.setActivity(null);
	}

	/** Closes the underlying IPC socket and resets local connection state. */
	public disconnect(): void {
		this.#ready = false;
		this.#lastPayloadHash = null;
		this.#buffer = Buffer.alloc(0);

		if (this.#socket) {
			try {
				this.#socket.destroy();
			} catch {
				// Ignore cleanup errors
			}
			this.#socket = null;
		}
	}

	#performHandshake(socket: Socket): Promise<void> {
		return new Promise((resolve, reject) => {
			let settled = false;
			let handshakeBuffer: Buffer = Buffer.alloc(0);

			const timer = setTimeout(() => {
				if (!settled) {
					settled = true;
					socket.destroy();
					reject(new Error("Discord IPC handshake timed out"));
				}
			}, 3_000);

			const onData = (chunk: Buffer): void => {
				handshakeBuffer = Buffer.concat([handshakeBuffer, chunk]);
				let decoded: {
					readonly frames: readonly DiscordIpcFrame[];
					readonly remainder: Buffer;
				};

				try {
					decoded = decodeIpcFrames(handshakeBuffer);
				} catch (error) {
					if (!settled) {
						settled = true;
						clearTimeout(timer);
						socket.destroy();
						reject(error instanceof Error ? error : new Error(String(error)));
					}
					return;
				}

				handshakeBuffer = decoded.remainder;

				for (const frame of decoded.frames) {
					if (
						frame.opcode === DISCORD_IPC_OPCODE.FRAME &&
						frame.payload.evt === "READY"
					) {
						if (!settled) {
							settled = true;
							clearTimeout(timer);
							socket.off("data", onData);
							this.#attachListeners(socket, handshakeBuffer);
							resolve();
						}
						return;
					}

					if (frame.opcode === DISCORD_IPC_OPCODE.CLOSE) {
						if (!settled) {
							settled = true;
							clearTimeout(timer);
							socket.destroy();
							reject(new Error("Discord IPC closed during handshake"));
						}
						return;
					}
				}
			};

			socket.on("data", onData);
			socket.once("error", (error) => {
				if (!settled) {
					settled = true;
					clearTimeout(timer);
					reject(error);
				}
			});
			socket.once("close", () => {
				if (!settled) {
					settled = true;
					clearTimeout(timer);
					reject(new Error("Discord IPC closed before READY"));
				}
			});

			const frame = encodeIpcFrame(DISCORD_IPC_OPCODE.HANDSHAKE, {
				v: 1,
				client_id: this.#clientId,
			});
			socket.write(frame);
		});
	}

	#attachListeners(socket: Socket, initialBuffer: Buffer): void {
		this.#buffer = initialBuffer;

		socket.on("data", (chunk: Buffer) => {
			this.#buffer = Buffer.concat([this.#buffer, chunk]);
			try {
				const decoded = decodeIpcFrames(this.#buffer);
				this.#buffer = decoded.remainder;

				for (const frame of decoded.frames) {
					if (frame.opcode === DISCORD_IPC_OPCODE.PING) {
						socket.write(encodeIpcFrame(DISCORD_IPC_OPCODE.PONG, frame.payload));
					} else if (frame.opcode === DISCORD_IPC_OPCODE.CLOSE) {
						this.disconnect();
					}
				}
			} catch {
				this.disconnect();
			}
		});

		socket.on("error", () => {
			this.disconnect();
		});

		socket.on("close", () => {
			this.disconnect();
		});
	}
}
