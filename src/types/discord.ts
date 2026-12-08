/** Large and small image assets displayed on a Discord Rich Presence card. */
export type DiscordActivityAssets = {
	/** Asset key or external URL for the large image. */
	readonly large_image?: string | undefined;
	/** Hover tooltip for the large image. */
	readonly large_text?: string | undefined;
	/** Asset key or external URL for the small badge image. */
	readonly small_image?: string | undefined;
	/** Hover tooltip for the small badge image. */
	readonly small_text?: string | undefined;
};

/** Start and end Unix timestamps (in seconds) for a Discord activity timer. */
export type DiscordActivityTimestamps = {
	/** Activity start time in Unix seconds. */
	readonly start?: number | undefined;
	/** Activity end time in Unix seconds. */
	readonly end?: number | undefined;
};

/** Clickable link button shown on a Discord Rich Presence card. */
export type DiscordActivityButton = {
	/** Button label (1 to 32 characters). */
	readonly label: string;
	/** Target HTTP(S) URL. */
	readonly url: string;
};

/** Discord `SET_ACTIVITY` payload. */
export type DiscordActivity = {
	/** Top status line. */
	readonly details?: string | undefined;
	/** Second status line. */
	readonly state?: string | undefined;
	/** Optional elapsed or remaining timer. */
	readonly timestamps?: DiscordActivityTimestamps | undefined;
	/** Optional large and small image assets. */
	readonly assets?: DiscordActivityAssets | undefined;
	/** Optional clickable buttons (at most two). */
	readonly buttons?: readonly DiscordActivityButton[] | undefined;
	/** Whether the activity represents a joinable game instance. */
	readonly instance?: boolean | undefined;
};

/** Binary opcodes used by Discord's local IPC socket protocol. */
export const DISCORD_IPC_OPCODE = {
	HANDSHAKE: 0,
	FRAME: 1,
	CLOSE: 2,
	PING: 3,
	PONG: 4,
} as const;

/** Union of valid Discord IPC opcode values. */
export type DiscordIpcOpcode = (typeof DISCORD_IPC_OPCODE)[keyof typeof DISCORD_IPC_OPCODE];

/** Decoded Discord IPC packet containing an opcode and JSON object payload. */
export type DiscordIpcFrame = {
	/** Packet opcode. */
	readonly opcode: DiscordIpcOpcode;
	/** Parsed UTF-8 JSON object body. */
	readonly payload: Record<string, unknown>;
};
