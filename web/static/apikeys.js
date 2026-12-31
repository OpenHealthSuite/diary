// OpenFoodDiary - API keys config box
// Talks to the JSON API (/api/apikeys). The box is only rendered when API
// keys are enabled on the server, so every lookup here no-ops elsewhere.

(function () {
  const listEl = document.getElementById('apikeys-list');
  if (!listEl) return;

  const labelEl = document.getElementById('apikeys-new-label');
  const createBtn = document.getElementById('apikeys-create-btn');
  const secretEl = document.getElementById('apikeys-secret');
  const errorEl = document.getElementById('apikeys-error');

  function showError(message) {
    errorEl.textContent = message;
    errorEl.style.display = message ? 'block' : 'none';
  }

  async function apiJSON(method, url, body) {
    const opts = { method: method, headers: { accept: 'application/json' } };
    if (body !== undefined) {
      opts.headers['content-type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const resp = await fetch(url, opts);
    let payload = null;
    try {
      payload = await resp.json();
    } catch (e) {
      payload = null;
    }
    if (!resp.ok) {
      const message = payload && payload.message ? payload.message : 'Request failed (' + resp.status + ')';
      throw new Error(message);
    }
    return payload;
  }

  function keyRow(key) {
    const row = document.createElement('div');
    row.className = 'input-row';

    const info = document.createElement('span');
    info.className = 'apikeys-key-info';
    const label = document.createElement('strong');
    label.textContent = key.label;
    const created = document.createElement('small');
    created.textContent = ' - created ' + new Date(key.createdAt).toLocaleDateString();
    info.appendChild(label);
    info.appendChild(created);

    const del = document.createElement('button');
    del.type = 'button';
    del.textContent = 'Delete';
    del.addEventListener('click', function () {
      deleteKey(key.id, del);
    });

    row.appendChild(info);
    row.appendChild(del);
    return row;
  }

  async function refresh() {
    try {
      const keys = await apiJSON('GET', '/api/apikeys');
      listEl.textContent = '';
      if (keys.length === 0) {
        const empty = document.createElement('span');
        empty.textContent = 'No API keys yet.';
        listEl.appendChild(empty);
        return;
      }
      keys.forEach(function (k) {
        listEl.appendChild(keyRow(k));
      });
    } catch (e) {
      listEl.textContent = '';
      showError(e.message);
    }
  }

  async function deleteKey(id, button) {
    showError('');
    button.disabled = true;
    try {
      await apiJSON('DELETE', '/api/apikeys/' + encodeURIComponent(id));
      await refresh();
    } catch (e) {
      button.disabled = false;
      showError(e.message);
    }
  }

  function showSecret(created) {
    secretEl.textContent = '';
    const heading = document.createElement('div');
    heading.textContent = 'Copy your new API key secret now - it is shown exactly once.';
    const idLine = document.createElement('div');
    idLine.textContent = 'Key id: ' + created.id;
    const secret = document.createElement('code');
    secret.textContent = created.secret;
    const copy = document.createElement('button');
    copy.type = 'button';
    copy.textContent = 'Copy secret';
    copy.addEventListener('click', function () {
      navigator.clipboard.writeText(created.secret).then(function () {
        copy.textContent = 'Copied!';
      });
    });
    secretEl.appendChild(heading);
    secretEl.appendChild(idLine);
    secretEl.appendChild(secret);
    secretEl.appendChild(copy);
    secretEl.style.display = 'block';
  }

  async function createKey() {
    const label = labelEl.value.trim();
    if (label === '') {
      showError('Enter a label for the key.');
      return;
    }
    showError('');
    createBtn.disabled = true;
    try {
      const created = await apiJSON('POST', '/api/apikeys', { label: label });
      labelEl.value = '';
      showSecret(created);
      await refresh();
    } catch (e) {
      showError(e.message);
    } finally {
      createBtn.disabled = false;
    }
  }

  createBtn.addEventListener('click', createKey);
  labelEl.addEventListener('keydown', function (event) {
    if (event.key === 'Enter') {
      event.preventDefault();
      createKey();
    }
  });

  refresh();
})();