export interface ForwardAddressItem {
  id: number;
  address: string;
  copying: boolean;
}

export type ForwardAddressAction =
  | { type: "none" }
  | { type: "copy"; text: string; label: string }
  | { type: "modal"; title: string; items: ForwardAddressItem[] };

const splitAddressEntries = (value: string): string[] => {
  return value
    .split(",")
    .map((item) => item.trim())
    .filter((item) => item);
};

const formatAddressWithPort = (ip: string, port: number): string => {
  if (ip.includes(":") && !ip.startsWith("[")) {
    return `[${ip}]:${port}`;
  }

  return `${ip}:${port}`;
};

export const formatInAddress = (ipString: string, port: number): string => {
  if (!ipString) {
    return "";
  }

  const items = splitAddressEntries(ipString);

  if (items.length === 0) {
    return "";
  }

  const hasPort = /:\d+$/.test(items[0]);

  if (hasPort) {
    if (items.length === 1) {
      return items[0];
    }

    return `${items[0]} (+${items.length - 1}个)`;
  }

  if (!port) {
    return "";
  }

  if (items.length === 1) {
    return formatAddressWithPort(items[0], port);
  }

  return `${formatAddressWithPort(items[0], port)} (+${items.length - 1}个)`;
};

export const formatRemoteAddress = (addressString: string): string => {
  if (!addressString) {
    return "";
  }

  const addresses = splitAddressEntries(addressString);

  if (addresses.length === 0) {
    return "";
  }

  if (addresses.length === 1) {
    return addresses[0];
  }

  return `${addresses[0]} (+${addresses.length - 1})`;
};

export const hasMultipleAddresses = (addressString: string): boolean => {
  if (!addressString) {
    return false;
  }

  return splitAddressEntries(addressString).length > 1;
};

export const resolveForwardAddressAction = (
  addressString: string,
  port: number | null,
  title: string,
): ForwardAddressAction => {
  if (!addressString) {
    return { type: "none" };
  }

  let addresses: string[];

  if (port !== null) {
    const items = splitAddressEntries(addressString);

    if (items.length <= 1) {
      return {
        type: "copy",
        text: formatInAddress(addressString, port),
        label: title,
      };
    }

    const hasPort = /:\d+$/.test(items[0]);

    addresses = hasPort
      ? items
      : items.map((ip) => formatAddressWithPort(ip, port));
  } else {
    addresses = splitAddressEntries(addressString);

    if (addresses.length <= 1) {
      return {
        type: "copy",
        text: addressString,
        label: title,
      };
    }
  }

  return {
    type: "modal",
    title: `${title} (${addresses.length}个)`,
    items: addresses.map((address, index) => ({
      id: index,
      address,
      copying: false,
    })),
  };
};

// ─── Target address validation ──────────────────────────────────────
// Shared by the forward form, the ny JSON import and the pipe import so all
// three accept the same targets: IPv4, hostname/domain and bracketed IPv6,
// always with an explicit port in 1-65535.

const IPV4_HOST =
  /^(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)\.(25[0-5]|2[0-4][0-9]|[01]?[0-9][0-9]?)$/;
const IPV6_HOST =
  /^((([0-9a-fA-F]{1,4}:){7}([0-9a-fA-F]{1,4}|:))|(([0-9a-fA-F]{1,4}:){6}(:[0-9a-fA-F]{1,4}|((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(([0-9a-fA-F]{1,4}:){5}(((:[0-9a-fA-F]{1,4}){1,2})|:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3})|:))|(([0-9a-fA-F]{1,4}:){4}(((:[0-9a-fA-F]{1,4}){1,3})|((:[0-9a-fA-F]{1,4})?:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){3}(((:[0-9a-fA-F]{1,4}){1,4})|((:[0-9a-fA-F]{1,4}){0,2}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){2}(((:[0-9a-fA-F]{1,4}){1,5})|((:[0-9a-fA-F]{1,4}){0,3}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(([0-9a-fA-F]{1,4}:){1}(((:[0-9a-fA-F]{1,4}){1,6})|((:[0-9a-fA-F]{1,4}){0,4}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:))|(:(((:[0-9a-fA-F]{1,4}){1,7})|((:[0-9a-fA-F]{1,4}){0,5}:((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)(\.(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)){3}))|:)))$/;
const HOSTNAME =
  /^[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9\-]{0,61}[a-zA-Z0-9])?)*$/;

export interface ForwardTargetAddress {
  host: string;
  port: number;
}

export const parseForwardTargetAddress = (
  value: string,
): ForwardTargetAddress | null => {
  const address = value.trim();

  if (!address) return null;

  let host: string;
  let portText: string;

  if (address.startsWith("[")) {
    const close = address.indexOf("]");

    if (close < 0) return null;
    host = address.slice(1, close);
    if (address[close + 1] !== ":") return null;
    portText = address.slice(close + 2);
    if (!IPV6_HOST.test(host)) return null;
  } else {
    const colon = address.lastIndexOf(":");

    if (colon <= 0) return null;
    host = address.slice(0, colon);
    portText = address.slice(colon + 1);
    // IPv6 literals must be wrapped in brackets so the port is unambiguous.
    if (host.includes(":")) return null;
    if (!IPV4_HOST.test(host) && !HOSTNAME.test(host)) return null;
  }

  if (!/^\d{1,5}$/.test(portText)) return null;

  const port = Number(portText);

  if (port < 1 || port > 65535) return null;

  return { host, port };
};

export const isValidForwardTargetAddress = (value: string): boolean =>
  parseForwardTargetAddress(value) !== null;
