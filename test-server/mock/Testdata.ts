import {v4 as uuidv4} from "uuid";

export const PRIMITIVES_START = '2024-01-01T00:00:00.000Z';

export function GenerateTestPrimitives() {
  const count = 100;
  const startMs = new Date(PRIMITIVES_START).getTime();
  const values = [];
  for (let i = 0; i < count; i++) {
    const dt = new Date(startMs + i * 60_000);
    values.push({
      guid:            uuidv4(),
      dateTimeOffset:  dt.toISOString(),
      date:            dt.toISOString().substring(0, 10),
      int64:           i * 1_000_000_000,
      int32:           i,
      int16:           i,
      decimal:         (i * 0.5).toFixed(3),
      double:          Math.sin(i * Math.PI / 50),
      boolean:         i % 2 === 0,
      string:          `item-${String(i).padStart(3, '0')}`,
    });
  }
  return values;
}

const ROOMS = ['Living room', 'Kitchen', 'Bedroom', 'Bathroom', "Children's room", 'Hallway'];

const ROOM_TEMPERATURES: Record<string, number> = {
  'Living room': 21,
  Kitchen: 20,
  Bedroom: 18.5,
  Bathroom: 22.5,
  "Children's room": 20.5,
  Hallway: 19,
};

const OUTDOOR_SENSOR_ID = ROOMS.length + 1;

function dailyCurve(epochMs: number, peakHour: number): number {
  const hour = (epochMs / 3_600_000) % 24;
  return Math.cos(((hour - peakHour) / 24) * 2 * Math.PI);
}

function roundTo(value: number, decimals: number): number {
  const factor = 10 ** decimals;
  return Math.round(value * factor) / factor;
}

function temperatureAt(epochMs: number, room: string | null): number {
  if (room === null) {
    return roundTo(7 + 5 * dailyCurve(epochMs, 15) + (Math.random() - 0.5) * 0.6, 1);
  }
  return roundTo(ROOM_TEMPERATURES[room] + 0.8 * dailyCurve(epochMs, 18) + (Math.random() - 0.5) * 0.3, 1);
}

function airPressureAt(epochMs: number): number {
  return roundTo(1013 + 6 * Math.sin((epochMs / (30 * 3_600_000)) * 2 * Math.PI) + (Math.random() - 0.5) * 0.4, 2);
}

export function GenerateTemperatures()
{
  const count = 1000;
  let values = [];
  let startTime = (new Date()).getTime() - (count * 60 * 1000);
  for(let i = 0; i < count; i++)
  {
    let epochMs = startTime + (i * 60 * 1000) + Math.floor(Math.random() * 10000);
    let time = (new Date(epochMs)).toISOString();
    let microseconds = String(Math.floor(Math.random() * 1000)).padStart(3, '0');
    let sampledAt = time.replace(/\.(\d{3})Z$/, `.$1${microseconds}Z`);
    let measurementDate = time.substring(0, 10);
    let sensorId = (i % OUTDOOR_SENSOR_ID) + 1;
    let room = sensorId === OUTDOOR_SENSOR_ID ? null : ROOMS[sensorId - 1];
    values.push({
      id: uuidv4(),
      time: time,
      room: room,
      temperature: temperatureAt(epochMs, room),
      sampledAt: sampledAt,
      measurementDate: measurementDate,
      epoch: epochMs,
      sensorId: sensorId,
      qualityCode: Math.random() < 0.9 ? 0 : (Math.random() < 0.5 ? 1 : 2),
      value1: Math.sin(i) + Math.random(),
      value2: Math.cos(i) + Math.random(),
      value3: Math.log2(i + 1) + Math.random(),
      pressure: airPressureAt(epochMs),
      isOutdoor: sensorId === OUTDOOR_SENSOR_ID,
      unit: '°C'
    });
  }
  return values;
}

export function GenerateRooms() {
  return ROOMS.map((name) => ({ id: uuidv4(), name }));
}

type DeviceEvent = { device: string; level: string; message: () => string };

const DEVICE_EVENTS: DeviceEvent[] = [
  { device: 'Window contact', level: 'info', message: () => 'Window opened' },
  { device: 'Window contact', level: 'info', message: () => 'Window closed' },
  { device: 'Motion sensor', level: 'info', message: () => 'Motion detected' },
  { device: 'Light', level: 'info', message: () => 'Light switched on' },
  { device: 'Light', level: 'info', message: () => 'Light switched off' },
  { device: 'Thermostat', level: 'info', message: () => `Heating set to ${(19 + Math.random() * 4).toFixed(1)} °C` },
  { device: 'Smoke detector', level: 'info', message: () => 'Self-test passed' },
  { device: 'Window contact', level: 'warning', message: () => 'Window open for 30 minutes while heating' },
  { device: 'Motion sensor', level: 'warning', message: () => `Battery low (${5 + Math.floor(Math.random() * 16)} %)` },
  { device: 'Thermostat', level: 'error', message: () => 'Thermostat offline' },
  { device: 'Smoke detector', level: 'error', message: () => 'Smoke detector not responding' },
];

function randomDeviceEvent(): DeviceEvent {
  const chance = Math.random();
  const level = chance < 0.85 ? 'info' : chance < 0.97 ? 'warning' : 'error';
  const candidates = DEVICE_EVENTS.filter((event) => event.level === level);
  return candidates[Math.floor(Math.random() * candidates.length)];
}

export function GenerateDeviceEvents() {
  const count = 300;
  const durationMs = 1000 * 60 * 1000;
  const startTime = Date.now() - durationMs;
  const values = [];
  for (let i = 0; i < count; i++) {
    const guaranteedIndex = i - (count - DEVICE_EVENTS.length);
    const event = guaranteedIndex >= 0 ? DEVICE_EVENTS[guaranteedIndex] : randomDeviceEvent();
    const epochMs = startTime + Math.floor((i * durationMs) / count) + Math.floor(Math.random() * 10000);
    values.push({
      id: uuidv4(),
      time: new Date(epochMs).toISOString(),
      room: ROOMS[i % ROOMS.length],
      device: event.device,
      level: event.level,
      message: event.message(),
    });
  }
  return values;
}
