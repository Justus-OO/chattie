import { apiClient } from './client'; 

export const billingService = {
  /**
   * Fetch all active subscription plans from the database via the backend.
   * @returns {Promise<Array>} Plans identified by tier name and billing duration.
   */
  getPlans: async () => {
    const response = await apiClient.get('/subscriptions/plans');
    return response.data;
  },

  /**
   * Initialize a checkout session using the country-aware provider selected by the backend.
   * 
   * @param {number} planId The duration in months (e.g., 1 or 6).
   * @param {string} tierName The paid subscription tier (premium or ultra).
   * @returns {Promise<Object>} Provider checkout details and a durable billing_reference.
   */
  initiateUpgrade: async (planId = 1, tierName = 'premium') => {
    const response = await apiClient.post('/subscriptions/upgrade', { plan_id: planId, tier_name: tierName });
    return response.data;
  },

  /**
   * Verify a successful Stripe or Paystack payment.
   * Triggers the database upgrade and WebSocket unlocks on the backend.
   * 
   * @param {Object} params The verification parameters
   * @param {string} [params.sessionId] Stripe session_id
   * @param {string} [params.reference] Paystack reference
   * @param {number|string} params.months Duration purchased
   * @returns {Promise<Object>} Success message
   */
  verifyPayment: async ({ sessionId, reference, months }) => {
    const queryParams = new URLSearchParams();
    
    if (sessionId) queryParams.append('session_id', sessionId);
    if (reference) queryParams.append('reference', reference);
    if (months) queryParams.append('months', months.toString());

    // Send as GET because your Go backend VerifyPayment handler reads from r.URL.Query()
    const response = await apiClient.get(`/subscriptions/verify?${queryParams.toString()}`);
    return response.data;
  },

  getMpesaPaymentStatus: async (billingReference) => {
    const response = await apiClient.get('/subscriptions/mpesa/status', {
      params: { billing_reference: billingReference }
    });
    return response.data;
  },

  getPaymentMethods: async () => {
    const response = await apiClient.get('/subscriptions/payment-methods');
    return response.data;
  },

  removePaymentMethod: async (id) => {
    const response = await apiClient.delete(`/subscriptions/payment-methods/${encodeURIComponent(id)}`);
    return response.data;
  },
};