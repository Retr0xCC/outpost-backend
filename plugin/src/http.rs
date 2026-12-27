//! Async WASI 0.3 HTTP client (`wasi:http/client@0.3.0`) generated with the exact same
//! `wit-bindgen 0.64.1` runtime used by `pumpkin-plugin-api 0.3.0`.

use futures::future;
use wit_bindgen::StreamResult;

use crate::config::PluginConfig;

#[allow(clippy::all, dead_code, unused_imports)]
mod wasi_http_bindings {
    wit_bindgen::generate!({
        path: "wit",
        world: "http-client",
        generate_all,
    });
}

use wasi_http_bindings::wasi::http::client;
use wasi_http_bindings::wasi::http::types::{
    ErrorCode, Fields, Method, Request, RequestOptions, Response, Scheme,
};
use wasi_http_bindings::{wit_future, wit_stream};

const HTTP_TIMEOUT_NS: u64 = 2_500_000_000; // 2.5 seconds (loopback responds in <2ms)
const MAX_RESPONSE_BYTES: usize = 64 * 1024;

pub async fn post_json(
    cfg: &PluginConfig,
    path: &str,
    json_body: &str,
) -> Result<(u16, String), String> {
    send_request(cfg, Method::Post, path, Some(json_body.as_bytes().to_vec())).await
}

pub async fn get_json(cfg: &PluginConfig, path: &str) -> Result<(u16, String), String> {
    send_request(cfg, Method::Get, path, None).await
}

async fn send_request(
    cfg: &PluginConfig,
    method: Method,
    path: &str,
    body: Option<Vec<u8>>,
) -> Result<(u16, String), String> {
    let parsed = cfg.parse_backend_url()?;

    let mut header_entries: Vec<(String, Vec<u8>)> = vec![
        ("accept".to_string(), b"application/json".to_vec()),
        ("user-agent".to_string(), b"outpost-auth-pumpkin/0.1".to_vec()),
    ];
    if let Some(ref bytes) = body {
        header_entries.push(("content-type".to_string(), b"application/json".to_vec()));
        header_entries.push((
            "content-length".to_string(),
            bytes.len().to_string().into_bytes(),
        ));
    }
    if !cfg.internal_secret.is_empty() {
        header_entries.push((
            "x-internal-secret".to_string(),
            cfg.internal_secret.as_bytes().to_vec(),
        ));
    }

    let headers = Fields::from_list(&header_entries)
        .map_err(|e| format!("failed to build HTTP headers: {e:?}"))?;

    let options = RequestOptions::new();
    let _ = options.set_connect_timeout(Some(HTTP_TIMEOUT_NS));
    let _ = options.set_first_byte_timeout(Some(HTTP_TIMEOUT_NS));
    let _ = options.set_between_bytes_timeout(Some(HTTP_TIMEOUT_NS));

    let (trailers_tx, trailers_rx) =
        wit_future::new::<Result<Option<Fields>, ErrorCode>>(|| Ok(None));

    let (body_writer_and_bytes, body_rx) = match body {
        Some(bytes) => {
            let (body_tx, body_rx) = wit_stream::new::<u8>();
            (Some((body_tx, bytes)), Some(body_rx))
        }
        None => (None, None),
    };

    let (request, transmit_done) = Request::new(headers, body_rx, trailers_rx, Some(options));
    request
        .set_method(&method)
        .map_err(|_| "invalid HTTP method".to_string())?;
    let scheme = if parsed.is_https {
        Scheme::Https
    } else {
        Scheme::Http
    };
    request
        .set_scheme(Some(&scheme))
        .map_err(|_| "invalid HTTP scheme".to_string())?;
    request
        .set_authority(Some(&parsed.authority))
        .map_err(|_| format!("invalid HTTP authority: {}", parsed.authority))?;

    let full_path = format!("{}{}", parsed.base_path, path);
    request
        .set_path_with_query(Some(&full_path))
        .map_err(|_| format!("invalid HTTP path: {full_path}"))?;

    // Drive request body streaming and client::send concurrently in the SAME executor task!
    let send_fut = client::send(request);
    let write_fut = async move {
        if let Some((mut body_tx, bytes)) = body_writer_and_bytes {
            let _ = body_tx.write_all(bytes).await;
            drop(body_tx);
        }
        let _ = trailers_tx.write(Ok(None)).await;
    };

    let (send_res, _) = future::join(send_fut, write_fut).await;
    drop(transmit_done);

    let response = send_res.map_err(|e| format!("wasi:http send error: {e:?}"))?;
    let status = response.get_status_code();

    let (resp_res_tx, resp_res_rx) =
        wit_future::new::<Result<(), ErrorCode>>(|| Ok(()));
    let (mut resp_stream, resp_trailers) = Response::consume_body(response, resp_res_rx);

    let mut out = Vec::new();
    let mut chunk = Vec::with_capacity(4096);
    loop {
        let (result, buf) = resp_stream.read(chunk).await;
        chunk = buf;
        if !chunk.is_empty() {
            let remaining = MAX_RESPONSE_BYTES.saturating_sub(out.len());
            let take = chunk.len().min(remaining);
            out.extend_from_slice(&chunk[..take]);
            chunk.clear();
        }
        match result {
            StreamResult::Complete(_) => {
                if out.len() >= MAX_RESPONSE_BYTES {
                    break;
                }
            }
            StreamResult::Dropped | StreamResult::Cancelled => break,
        }
    }

    drop(resp_stream);
    drop(resp_trailers);
    drop(resp_res_tx);

    let text = String::from_utf8(out)
        .map_err(|e| format!("non-UTF8 HTTP response body: {e}"))?;
    Ok((status, text))
}
