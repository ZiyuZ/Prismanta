use prismanta_flash::CameraModel;

fn main() {
    println!(
        "prismanta-cli initialized (target: {:?}, sim canvas: {}x{}, lut grid: {}^3)",
        CameraModel::LumixG100D,
        prismanta_sim::SIM_WIDTH,
        prismanta_sim::SIM_HEIGHT,
        prismanta_lut::CAMERA_LUT_GRID_SIZE,
    );
}
