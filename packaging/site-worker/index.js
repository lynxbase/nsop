// The download site of nsop: answers the installer, the version of the
// newest release and the files of every release from the bucket the release
// workflow uploads to. Any other path goes on to the server of the host name.

function served(path) {
  return path === '/install.sh' || path === '/latest' || path.startsWith('/dist/');
}

function text(status, body, headers = {}) {
  return new Response(body, {
    status,
    headers: { 'content-type': 'text/plain; charset=utf-8', ...headers },
  });
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    if (!served(url.pathname)) {
      return fetch(request);
    }
    if (request.method !== 'GET' && request.method !== 'HEAD') {
      return text(405, 'method not allowed\n', { allow: 'GET, HEAD' });
    }
    let key;
    try {
      key = decodeURIComponent(url.pathname.slice(1));
    } catch {
      return text(404, 'not found\n');
    }

    let object;
    try {
      object =
        request.method === 'HEAD'
          ? await env.RELEASES.head(key)
          : await env.RELEASES.get(key, { onlyIf: request.headers, range: request.headers });
    } catch (err) {
      // The bucket refuses a range outside the object.
      if (request.headers.has('range')) {
        return text(416, 'range not satisfiable\n');
      }
      throw err;
    }
    if (object === null) {
      return text(404, 'not found\n');
    }

    const headers = new Headers();
    object.writeHttpMetadata(headers);
    headers.set('etag', object.httpEtag);
    headers.set('last-modified', object.uploaded.toUTCString());
    headers.set('accept-ranges', 'bytes');
    if (request.method === 'HEAD') {
      headers.set('content-length', String(object.size));
      return new Response(null, { headers });
    }
    // Without a body a condition of the request did not hold.
    if (!('body' in object)) {
      const unchanged = request.headers.has('if-none-match') || request.headers.has('if-modified-since');
      return new Response(null, { status: unchanged ? 304 : 412, headers });
    }
    const offset = object.range?.offset ?? object.size - (object.range?.suffix ?? object.size);
    const length = object.range?.length ?? object.size - offset;
    // A range the bucket could not serve comes back as the whole object.
    if (request.headers.has('range') && length < object.size) {
      headers.set('content-range', `bytes ${offset}-${offset + length - 1}/${object.size}`);
      return new Response(object.body, { status: 206, headers });
    }
    return new Response(object.body, { headers });
  },
};
