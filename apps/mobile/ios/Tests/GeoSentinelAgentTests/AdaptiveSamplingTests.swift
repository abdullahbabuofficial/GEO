import XCTest
@testable import GeoSentinelAgent

final class AdaptiveSamplingTests: XCTestCase {
    func testRecordingUsesTighterDistanceFilter() {
        let policy = DefaultAdaptiveSampling()
        let live = policy.distanceFilterMeters(context: SamplingContext(recordingTrip: false))
        let trip = policy.distanceFilterMeters(context: SamplingContext(recordingTrip: true))
        XCTAssertLessThan(trip, live)
    }
}
