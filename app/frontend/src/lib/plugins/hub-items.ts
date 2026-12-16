/** One language or Indexer as the shared Add-ons list shows it. */
export interface HubItem {
	key: string;
	name: string;
	/** The words under the name. */
	about: string;
	/** Two or three letters in the icon square. */
	mark: string;
	/** The middle and right columns of the list, and the card's chip. */
	group: string;
	fact: string;
	installed: boolean;
	/** The name's own language, so it is read and drawn right. */
	lang?: string;
}
