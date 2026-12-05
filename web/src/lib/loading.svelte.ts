// Requests in flight, for the LoadingBar. The API client counts its own
// fetches; anything else slow can wrap its promise in track().

export const loading = $state({ pending: 0 });

export async function track<T>(work: Promise<T>): Promise<T> {
	loading.pending++;
	try {
		return await work;
	} finally {
		loading.pending--;
	}
}
