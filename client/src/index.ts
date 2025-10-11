import './styles/landing.css';

async function checkSystemStatus() {
  try {
    const response = await fetch('/api/version');
    const data = await response.json();

    const statusEl = document.getElementById('status');
    const versionEl = document.getElementById('version');

    if (statusEl) {
      statusEl.textContent = 'Online';
      statusEl.style.color = '#4ade80';
    }
    if (versionEl) {
      versionEl.textContent = `v${data.version} (${data.build_time})`;
    }
  } catch (error) {
    const statusEl = document.getElementById('status');
    if (statusEl) {
      statusEl.textContent = 'Offline';
      statusEl.style.color = '#ef4444';
    }
  }
}

// Check status on load
if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', () => checkSystemStatus());
} else {
  checkSystemStatus();
}
