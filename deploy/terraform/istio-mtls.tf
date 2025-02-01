# ─── Istio STRICT mTLS (spec compliance) ───────────────────────────────────────
# Enforces mTLS for all internal traffic in the audit namespace.

resource "kubernetes_manifest" "peer_auth_strict" {
  manifest = {
    apiVersion = "security.istio.io/v1beta1"
    kind       = "PeerAuthentication"
    metadata = {
      name      = "default"
      namespace = kubernetes_namespace.audit.metadata[0].name
    }
    spec = {
      mtls = {
        mode = "STRICT"
      }
    }
  }

  depends_on = [helm_release.istiod, kubernetes_namespace.audit]
}
