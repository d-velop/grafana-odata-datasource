using test from '../db/data-model';

service TestService {
  entity Temperatures @readonly as projection on test.Temperatures;
  entity Rooms @readonly as projection on test.Rooms;
  entity DeviceEvents @readonly as projection on test.DeviceEvents;
  entity TestPrimitives @readonly as projection on test.TestPrimitives;
}
