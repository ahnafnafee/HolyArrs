// The owner's account picker in Settings > Users: an account linked to someone else shows whose it is and cannot be picked.
export type ServerAccount = { id: string; name: string; taken_by?: number; taken_name?: string };

export function accountChoice(a: ServerAccount, userId: number, t: (key: string, vars?: Record<string, string | number>) => string): { label: string; taken: boolean } {
	if (!a.taken_by || a.taken_by === userId) return { label: a.name, taken: false };
	return { label: `${a.name} · ${t('settings.users.accountLinked', { name: a.taken_name ?? '' })}`, taken: true };
}

// A person's link to a media server account: Jellyfin, Emby, Silo, or a plugin's server ("plugin:<id>"). Plugin links are set by the owner only, never by signing in.
export const isServerLink = (provider: string): boolean => provider === 'jellyfin' || provider === 'emby' || provider === 'silo' || isPluginLink(provider);
export const isPluginLink = (provider: string): boolean => provider.startsWith('plugin:') && provider.length > 7;
/** The server's name as a person reads it: the plugin's id for a plugin server. */
export const linkWord = (provider: string): string => (provider === 'emby' ? 'Emby' : provider === 'silo' ? 'Silo' : isPluginLink(provider) ? provider.slice(7) : 'Jellyfin');
