//! Server-side authentication plugin for Pumpkin MC.
//!
//! Pure configuration and protocol parsing live in [`config`] and [`protocol`] so they can
//! be unit-tested natively. The WebAssembly plugin implementation lives in [`plugin`] and
//! compiles for `wasm32-wasip3` against `pumpkin-plugin-api = 0.3.0`.

pub mod config;
pub mod groups;
pub mod i18n;
pub mod protocol;

#[cfg(target_arch = "wasm32")]
mod http;
#[cfg(target_arch = "wasm32")]
mod plugin;
#[cfg(target_arch = "wasm32")]
mod state;
