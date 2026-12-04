const PAYSTACK_SCRIPT_URL = 'https://js.paystack.co/v2/inline.js';
let paystackScriptPromise;

export const loadPaystackScript = (loadErrorMessage = 'Paystack checkout could not load.') => {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return Promise.reject(new Error(loadErrorMessage));
  }
  if (typeof window.PaystackPop === 'function') return Promise.resolve(window.PaystackPop);
  if (paystackScriptPromise) return paystackScriptPromise;

  paystackScriptPromise = new Promise((resolve, reject) => {
    let script = document.querySelector(`script[src="${PAYSTACK_SCRIPT_URL}"]`);
    const createdScript = !script;
    if (!script) {
      script = document.createElement('script');
      script.src = PAYSTACK_SCRIPT_URL;
      script.async = true;
    }

    let timeout;
    const cleanup = () => {
      window.clearTimeout(timeout);
      script.removeEventListener('load', onLoad);
      script.removeEventListener('error', onError);
    };
    const onLoad = () => {
      cleanup();
      if (typeof window.PaystackPop !== 'function') {
        reject(new Error(loadErrorMessage));
        return;
      }
      resolve(window.PaystackPop);
    };
    const onError = () => {
      cleanup();
      if (createdScript) script.remove();
      reject(new Error(loadErrorMessage));
    };

    script.addEventListener('load', onLoad, { once: true });
    script.addEventListener('error', onError, { once: true });
    timeout = window.setTimeout(() => {
      cleanup();
      if (createdScript) script.remove();
      reject(new Error(loadErrorMessage));
    }, 15000);
    if (createdScript) document.head.appendChild(script);
  }).catch((error) => {
    paystackScriptPromise = null;
    throw error;
  });

  return paystackScriptPromise;
};
